package links

import (
	"net/url"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

func Select(all []model.Link, finalURL string) map[string][]string {
	finalHost := ""
	if parsed, err := url.Parse(finalURL); err == nil {
		finalHost = parsed.Hostname()
	}
	result := map[string][]string{}
	selected := map[string]bool{}
	for _, pageType := range model.PageTypes {
		pool := candidatePool(all, pageType)
		if len(pool) == 0 {
			continue
		}
		urls := pick(all, ranked(all, pool, pageType, finalHost), pageType)
		result[pageType] = urls
		for _, u := range urls {
			selected[u] = true
		}
	}
	for i := range all {
		all[i].SelectedForCrawl = selected[all[i].URLNormalized]
	}
	return result
}

func candidatePool(all []model.Link, pageType string) []int {
	direct, sitemap := typedLinks(all, pageType)
	if pageType == model.PageIndustries && len(direct) == 0 && len(sitemap) == 0 {
		tagSolutionChildren(all)
		direct, sitemap = typedLinks(all, pageType)
	}
	if len(direct) > 0 {
		return direct
	}
	return sitemap
}

func typedLinks(all []model.Link, pageType string) (direct, sitemap []int) {
	for i, link := range all {
		if !hasType(link, pageType) {
			continue
		}
		if link.Region == model.RegionSitemap {
			sitemap = append(sitemap, i)
		} else {
			direct = append(direct, i)
		}
	}
	return direct, sitemap
}

func hasType(link model.Link, pageType string) bool {
	for _, t := range link.MatchedPageTypes {
		if t == pageType {
			return true
		}
	}
	return false
}

func tagSolutionChildren(all []model.Link) {
	for i, link := range all {
		if !link.IsInternal || !solutionChild(link.URLNormalized) {
			continue
		}
		all[i].MatchedPageTypes = append(all[i].MatchedPageTypes, model.PageIndustries)
		if all[i].MatchSource == "" {
			all[i].MatchSource = model.MatchURL
		}
	}
}

func solutionChild(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	segments := segmentsOf(strings.ToLower(parsed.Path))
	return len(segments) == 2 && (segments[0] == "solutions" || segments[0] == "solution")
}

func pick(all []model.Link, cands []candidate, pageType string) []string {
	switch pageType {
	case model.PageProducts:
		return productPicks(all, cands)
	case model.PageOffices:
		return topURLs(cands, 3)
	default:
		return []string{cands[0].url}
	}
}

func topURLs(cands []candidate, limit int) []string {
	var urls []string
	for _, c := range cands {
		if len(urls) == limit {
			break
		}
		urls = append(urls, c.url)
	}
	return urls
}
