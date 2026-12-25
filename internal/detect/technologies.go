package detect

import (
	"slices"
	"sort"
	"strings"
	"sync"

	wappalyzer "github.com/projectdiscovery/wappalyzergo"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	wappalyzerOnce   sync.Once
	wappalyzerClient *wappalyzer.Wappalyze
)

var techCategoryNames = func() map[int]string {
	names := map[int]string{}
	for id, item := range wappalyzer.GetCategoriesMapping() {
		names[id] = item.Name
	}
	return names
}()

type techHit struct {
	name       string
	categories []string
	pageURL    string
}

func (hit techHit) in(categories ...string) bool {
	for _, have := range hit.categories {
		if slices.Contains(categories, have) {
			return true
		}
	}
	return false
}

func techProof(hit techHit) model.Proof {
	return proof("technologies.wappalyzer", hit.pageURL, "wappalyzer: "+hit.name+" ("+strings.Join(hit.categories, ", ")+")", hit.name)
}

func wappalyzerInstance() *wappalyzer.Wappalyze {
	wappalyzerOnce.Do(func() {
		client, err := wappalyzer.New()
		if err == nil {
			wappalyzerClient = client
		}
	})
	return wappalyzerClient
}

func pageTechnologies(page model.Page) []techHit {
	key := cacheKey(page)
	if cached, ok := techCache.Load(key); ok {
		return cached.([]techHit)
	}
	client := wappalyzerInstance()
	if client == nil {
		return nil
	}
	hits := fingerprint(client, page)
	techCache.Store(key, hits)
	return hits
}

func fingerprint(client *wappalyzer.Wappalyze, page model.Page) []techHit {
	headers := techHeaders(page)
	var hits []techHit
	seen := map[string]bool{}
	for _, body := range []string{page.HTML, page.RawHTML} {
		if body == "" {
			continue
		}
		if len(body) > 262144 {
			body = body[:262144]
		}
		for name, info := range client.FingerprintWithCats(headers, []byte(body)) {
			if seen[name] {
				continue
			}
			seen[name] = true
			hit := techHit{name: name, pageURL: pageURL(page)}
			for _, id := range info.Cats {
				hit.categories = append(hit.categories, techCategoryNames[id])
			}
			hits = append(hits, hit)
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].name < hits[j].name })
	return hits
}

func techHeaders(page model.Page) map[string][]string {
	headers := map[string][]string{}
	for name, value := range page.ResponseHeaders {
		if strings.EqualFold(name, "set-cookie") {
			continue
		}
		headers[strings.ToLower(name)] = []string{value}
	}
	for _, cookie := range page.Cookies {
		if name := cookieName(cookie); name != "" {
			headers["set-cookie"] = append(headers["set-cookie"], name+"=x")
		}
	}
	return headers
}

func siteTechnologies(snapshot model.Snapshot) []techHit {
	pages := fetchedPages(snapshot)
	var hits []techHit
	hadHome := false
	for _, page := range pages {
		if page.PageType == model.PageHome || page.PageType == model.PageHomeOriginal {
			hadHome = true
			hits = append(hits, pageTechnologies(page)...)
		}
	}
	if !hadHome && len(pages) > 0 {
		hits = append(hits, pageTechnologies(pages[0])...)
	}
	return hits
}
