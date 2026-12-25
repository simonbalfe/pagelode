package crawl

import (
	"fmt"
	"slices"
	"time"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

func (r *run) finish() {
	now := time.Now().UTC()
	r.stampPages()
	r.stampEvidence()
	r.finalizeLinks(now)
	finished := time.Now().UTC()
	r.site.CrawlFinishedAt = &finished
}

func (r *run) stampPages() {
	for i := range r.pages {
		r.pages[i].PageID = r.nextPageID(r.pages[i].PageType)
		r.pages[i].CompanyID = r.input.CompanyID
		r.pages[i].CrawlID = r.site.CrawlID
	}
}

func (r *run) stampEvidence() {
	for i := range r.site.Evidence {
		r.site.Evidence[i].CompanyID = r.input.CompanyID
		r.site.Evidence[i].CrawlID = r.site.CrawlID
	}
}

func (r *run) finalizeLinks(now time.Time) {
	crawled := r.crawledURLs()
	r.links = links.Dedup(r.links)
	if r.crawler.options.RelevantLinks {
		r.links = slices.DeleteFunc(r.links, func(link model.Link) bool { return !r.relevantLink(link) })
	}
	for i := range r.links {
		r.links[i].CompanyID = r.input.CompanyID
		r.links[i].CrawlID = r.site.CrawlID
		r.links[i].DiscoveredAt = now
		if crawled[r.links[i].URLNormalized] {
			r.links[i].SelectedForCrawl = true
		}
	}
}

func (r *run) crawledURLs() map[string]bool {
	crawled := make(map[string]bool)
	for _, page := range r.pages {
		if page.PageType == model.PageHome || page.PageType == model.PageHomeOriginal {
			continue
		}
		for _, raw := range []string{page.RequestedURL, page.FinalURL} {
			if normalized, ok := links.Normalize(raw, ""); ok {
				crawled[normalized] = true
			}
		}
	}
	return crawled
}

func (r *run) relevantLink(link model.Link) bool {
	if link.Region == model.RegionSitemap {
		return len(link.MatchedPageTypes) > 0 || link.SelectedForCrawl || detect.RelevantLink(link, r.site.FinalDomain)
	}
	return link.IsInternal || detect.RelevantLink(link, r.site.FinalDomain)
}

func (r *run) nextPageID(pageType string) string {
	r.pageCounters[pageType]++
	if n := r.pageCounters[pageType]; n > 1 {
		return fmt.Sprintf("%s:%s:%d", r.site.CrawlID, pageType, n)
	}
	return r.site.CrawlID + ":" + pageType
}
