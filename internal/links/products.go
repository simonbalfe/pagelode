package links

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

const maxProductPicks = 5

var (
	productRoots = map[string]bool{"products": true, "product": true, "solutions": true, "solution": true, "platform": true, "features": true}
	accountLink  = regexp.MustCompile(`(?i)\b(login|log in|signin|sign in|signup|sign up|register|get started|start free|free trial|trial|demo|book a demo|account|dashboard)\b`)
)

type picks struct {
	urls []string
	seen map[string]bool
}

func (p *picks) add(u string) {
	p.urls = append(p.urls, u)
	p.seen[u] = true
}

func (p *picks) full() bool {
	return len(p.urls) == maxProductPicks
}

func productPicks(all []model.Link, cands []candidate) []string {
	index := productIndex(cands)
	indexLink := all[index.index]
	p := &picks{seen: map[string]bool{}}
	p.add(index.url)
	addRelatedProducts(p, all, cands, index)
	if productMenu(all, indexLink) {
		addMenuProducts(p, all, indexLink)
	}
	return p.urls
}

func productIndex(cands []candidate) candidate {
	for _, c := range cands {
		if parsed, err := url.Parse(c.url); err == nil && len(segmentsOf(parsed.Path)) == 1 {
			return c
		}
	}
	return cands[0]
}

func addRelatedProducts(p *picks, all []model.Link, cands []candidate, index candidate) {
	indexPath := childPrefix(index.url)
	for _, c := range cands {
		if p.full() {
			return
		}
		if p.seen[c.url] {
			continue
		}
		if sameMenu(all[index.index], all[c.index]) || productChild(c.url, indexPath) {
			p.add(c.url)
		}
	}
}

func addMenuProducts(p *picks, all []model.Link, indexLink model.Link) {
	for _, link := range all {
		if p.full() {
			return
		}
		if p.seen[link.URLNormalized] || !sameMenu(indexLink, link) || !menuProduct(link) {
			continue
		}
		p.add(link.URLNormalized)
	}
}

func childPrefix(raw string) string {
	if parsed, err := url.Parse(raw); err == nil {
		return strings.TrimRight(parsed.Path, "/") + "/"
	}
	return ""
}

func sameMenu(a, b model.Link) bool {
	return a.MenuGroup != "" && a.MenuGroup == b.MenuGroup && a.SourceURL == b.SourceURL
}

func productChild(raw, indexPath string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if indexPath != "/" && strings.HasPrefix(parsed.Path, indexPath) {
		return true
	}
	segments := segmentsOf(strings.ToLower(parsed.Path))
	return len(segments) >= 2 && productRoots[segments[0]]
}

func productMenu(all []model.Link, index model.Link) bool {
	if index.MenuGroup == "" || (index.Region != model.RegionHeader && index.Region != model.RegionNav) {
		return false
	}
	if strings.HasPrefix(index.MenuGroup, "s") {
		return true
	}
	for _, link := range all {
		if sameMenu(index, link) && !onlyProducts(link.MatchedPageTypes) {
			return false
		}
	}
	return true
}

func onlyProducts(types []string) bool {
	for _, t := range types {
		if t != model.PageProducts {
			return false
		}
	}
	return true
}

func menuProduct(link model.Link) bool {
	if !link.IsInternal || len(link.MatchedPageTypes) > 0 || accountLink.MatchString(link.AnchorText) {
		return false
	}
	parsed, err := url.Parse(link.URLNormalized)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	segments := segmentsOf(strings.ToLower(parsed.Path))
	if len(segments) == 0 || contentRoots[segments[0]] {
		return false
	}
	return !accountLink.MatchString(pathText(link.URLNormalized))
}
