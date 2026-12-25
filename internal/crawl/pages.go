package crawl

import (
	"context"
	"slices"

	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

type target struct {
	url   string
	types []string
}

func (r *run) crawlPages(ctx context.Context) {
	selection := r.discoverLinks(ctx)
	targets, byURL := r.selectTargets(selection)
	r.site.PagesFound += len(targets)
	crawled := r.fetchTargets(ctx, targets)
	crawled = append(crawled, r.probeMissing(ctx, selection, byURL)...)
	for _, page := range crawled {
		r.collectLinks(page.page.HTML, page.page.FinalURL, page.page.PageType)
	}
	r.crawledAntibot(crawled)
}

func (r *run) discoverLinks(ctx context.Context) map[string][]string {
	homeLinks := links.Extract(r.homePage.page.HTML, r.homeURL, r.site.FinalDomain, model.PageHome)
	if r.crawler.options.SitemapLazy && r.unmatched(homeLinks) {
		r.timed("sitemaps", func() bool { r.sitemaps(ctx); return true })
	}
	discovered := append(homeLinks, r.sitemapLinks...)
	links.Match(discovered)
	selection := links.Select(discovered, r.homeURL)
	r.links = append(r.links, discovered...)
	if r.originalHome != nil {
		r.collectLinks(r.originalHome.page.HTML, r.originalHome.page.FinalURL, model.PageHomeOriginal)
	}
	return selection
}

func (r *run) unmatched(menu []model.Link) bool {
	links.Match(menu)
	selection := links.Select(menu, r.homeURL)
	for _, pageType := range model.PageTypes {
		if len(selection[pageType]) == 0 {
			return true
		}
	}
	return false
}

func (r *run) collectLinks(html, pageURL, pageType string) {
	found := links.Extract(html, pageURL, r.site.FinalDomain, pageType)
	links.Match(found)
	r.links = append(r.links, found...)
}

func (r *run) selectTargets(selection map[string][]string) ([]*target, map[string]*target) {
	homeNormalized := r.homeNormalized()
	var targets []*target
	byURL := map[string]*target{}
	for _, pageType := range model.PageTypes {
		for _, raw := range selection[pageType] {
			normalized, ok := links.Normalize(raw, r.homeURL)
			switch {
			case !ok:
			case normalized == homeNormalized:
				r.addHomeType(pageType)
			case byURL[normalized] != nil:
				byURL[normalized].types = appendType(byURL[normalized].types, pageType)
			default:
				t := &target{url: normalized, types: []string{pageType}}
				byURL[normalized] = t
				targets = append(targets, t)
			}
		}
	}
	return targets, byURL
}

func (r *run) fetchTargets(ctx context.Context, targets []*target) []built {
	var crawled []built
	for index, t := range targets {
		if ctx.Err() != nil {
			r.recordUnattempted(targets[index:])
			break
		}
		kind := t.types[0]
		if slices.Contains(t.types, model.PagePricing) {
			kind = model.PagePricing
		}
		f := r.fetchPage(ctx, t.url, kind, false)
		if ctx.Err() != nil {
			r.recordUnattempted(targets[index:])
			break
		}
		page := r.buildPage(t.types[0], t.url, f)
		page.page.PageTypes = t.types
		if page.ok {
			r.site.PagesCrawled++
		}
		if r.keep(t.url, page) {
			crawled = append(crawled, page)
		}
	}
	return crawled
}

func (r *run) recordUnattempted(targets []*target) {
	for _, t := range targets {
		page := r.buildPage(t.types[0], t.url, fetched{method: "skipped", err: "site_timeout"})
		page.page.PageTypes = t.types
		r.keep(t.url, page)
	}
}

func (r *run) keep(normalized string, page built) bool {
	if index, duplicate := r.duplicateOf(page); duplicate {
		for _, pageType := range page.page.PageTypes {
			r.pages[index].PageTypes = appendType(r.pages[index].PageTypes, pageType)
		}
		r.pageIndex[normalized] = index
		return false
	}
	r.pageIndex[normalized] = len(r.pages)
	r.pages = append(r.pages, page.page)
	return page.ok
}

func (r *run) duplicateOf(page built) (int, bool) {
	if !page.ok || page.page.ContentHash == "" {
		return 0, false
	}
	for i := range r.pages {
		if r.pages[i].ContentHash == page.page.ContentHash && r.pages[i].PageType != model.PageHomeOriginal {
			return i, true
		}
	}
	return 0, false
}

func (r *run) addHomeType(pageType string) {
	for i := range r.pages {
		if r.pages[i].PageType == model.PageHome {
			r.pages[i].PageTypes = appendType(r.pages[i].PageTypes, pageType)
			return
		}
	}
}

func appendType(types []string, pageType string) []string {
	if slices.Contains(types, pageType) {
		return types
	}
	return append(types, pageType)
}
