package crawl

import (
	"context"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

var languageRoot = regexp.MustCompile(`^[a-z]{2}(?:[-_][a-z]{2})?$`)

func (r *run) probeMissing(ctx context.Context, selection map[string][]string, byURL map[string]*target) []built {
	var crawled []built
	for _, pageType := range model.PageTypes {
		if r.crawler.options.NoProbes || len(selection[pageType]) > 0 || ctx.Err() != nil {
			continue
		}
		if page, kept := r.probe(ctx, pageType, byURL); kept {
			crawled = append(crawled, page)
		}
	}
	return crawled
}

func (r *run) probe(ctx context.Context, pageType string, byURL map[string]*target) (built, bool) {
	homeNormalized := r.homeNormalized()
	for _, path := range links.ProbePaths[pageType] {
		normalized, ok := links.Normalize(path, r.origin+"/")
		if !ok || normalized == homeNormalized {
			continue
		}
		if existing, ok := byURL[normalized]; ok {
			r.addStoredType(existing.url, pageType)
			return built{}, false
		}
		f := r.fetchPage(ctx, normalized, pageType, true)
		if ctx.Err() != nil {
			return built{}, false
		}
		page := r.buildPage(pageType, normalized, f)
		if !r.probeAccepted(normalized, page) {
			continue
		}
		byURL[normalized] = &target{url: normalized, types: []string{pageType}}
		r.site.PagesFound++
		r.site.PagesCrawled++
		return page, r.keep(normalized, page)
	}
	return built{}, false
}

func (r *run) addStoredType(normalized, pageType string) {
	if index, stored := r.pageIndex[normalized]; stored {
		r.pages[index].PageTypes = appendType(r.pages[index].PageTypes, pageType)
	}
}

func (r *run) probeAccepted(probe string, page built) bool {
	if !r.distinctPage(page) || page.parsed.words < 50 {
		return false
	}
	finalNormalized, ok := links.Normalize(page.page.FinalURL, "")
	if !ok {
		return false
	}
	if finalNormalized != probe && r.redirectedToRoot(finalNormalized) {
		return false
	}
	home := r.homePage.parsed
	return home.title == "" || !strings.EqualFold(page.parsed.title, home.title) || contained(page.parsed.text, home.text) < 0.8
}

func (r *run) distinctPage(page built) bool {
	return page.ok &&
		page.page.HTTPStatus == 200 &&
		!links.SoftNotFound(page.parsed.title, page.parsed.h1) &&
		page.page.ContentHash != "" &&
		page.page.ContentHash != r.homePage.page.ContentHash
}

func (r *run) redirectedToRoot(finalNormalized string) bool {
	finalPath := strings.Trim(urlPath(finalNormalized), "/")
	return finalNormalized == r.homeNormalized() || finalPath == "" || languageRoot.MatchString(strings.ToLower(finalPath))
}

func contained(text, within string) float64 {
	available := map[string]bool{}
	for _, word := range strings.Fields(strings.ToLower(within)) {
		available[word] = true
	}
	words := strings.Fields(strings.ToLower(text))
	if len(words) == 0 {
		return 1
	}
	found := 0
	for _, word := range words {
		if available[word] {
			found++
		}
	}
	return float64(found) / float64(len(words))
}
