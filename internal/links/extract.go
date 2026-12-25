package links

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
	"golang.org/x/net/html"
)

type extractor struct {
	pageURL        string
	sourcePageType string
	base           string
	site           string
	groups         map[*html.Node]string
}

func Extract(document, pageURL, finalDomain, sourcePageType string) []model.Link {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(document))
	if err != nil {
		return nil
	}
	e := &extractor{
		pageURL:        pageURL,
		sourcePageType: sourcePageType,
		base:           baseURL(doc, pageURL),
		site:           RegisteredDomain(hostOnly(finalDomain)),
		groups:         map[*html.Node]string{},
	}
	var out []model.Link
	doc.Find("a[href], area[href]").Each(func(_ int, s *goquery.Selection) {
		if link, ok := e.link(s); ok {
			out = append(out, link)
		}
	})
	return out
}

func baseURL(doc *goquery.Document, pageURL string) string {
	if href, ok := doc.Find("base[href]").First().Attr("href"); ok {
		if resolved, ok := resolveURL(strings.TrimSpace(href), pageURL); ok {
			return resolved.String()
		}
	}
	return pageURL
}

func (e *extractor) link(s *goquery.Selection) (model.Link, bool) {
	raw, _ := s.Attr("href")
	raw = strings.TrimSpace(raw)
	lower := strings.ToLower(raw)
	if raw == "" || raw == "#" || strings.HasPrefix(lower, "javascript:") {
		return model.Link{}, false
	}
	normalized, ok := Normalize(raw, e.base)
	if !ok {
		return model.Link{}, false
	}
	link := model.Link{
		SourceURL:      e.pageURL,
		SourcePageType: e.sourcePageType,
		HrefRaw:        raw,
		URLNormalized:  normalized,
		AnchorText:     anchorText(s),
		Region:         region(s),
		MenuGroup:      menuGroup(s, e.groups),
	}
	if !strings.HasPrefix(lower, "mailto:") && !strings.HasPrefix(lower, "tel:") {
		e.setDomain(&link)
	}
	return link, true
}

func (e *extractor) setDomain(link *model.Link) {
	if parsed, err := url.Parse(link.URLNormalized); err == nil {
		link.LinkDomain = RegisteredDomain(parsed.Hostname())
		link.IsInternal = e.site != "" && link.LinkDomain == e.site
	}
}

func hostOnly(domain string) string {
	domain = strings.TrimSpace(strings.ToLower(domain))
	if strings.Contains(domain, "://") {
		if parsed, err := url.Parse(domain); err == nil {
			return parsed.Hostname()
		}
	}
	if i := strings.IndexAny(domain, "/:"); i >= 0 {
		domain = domain[:i]
	}
	return domain
}

func anchorText(s *goquery.Selection) string {
	if text := collapse(s.Text()); text != "" {
		return text
	}
	for _, attr := range []string{"aria-label", "title"} {
		if v, ok := s.Attr(attr); ok && collapse(v) != "" {
			return collapse(v)
		}
	}
	if v, ok := s.Attr("alt"); ok && goquery.NodeName(s) == "area" && collapse(v) != "" {
		return collapse(v)
	}
	alt := ""
	s.Find("img[alt]").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		v, _ := img.Attr("alt")
		alt = collapse(v)
		return alt == ""
	})
	return alt
}

func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
