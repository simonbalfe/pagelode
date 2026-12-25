package links

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	salesAnchor = regexp.MustCompile(`(?i)\bsales\b`)
	trustTiers  = map[string]int{"security": 3, "trust": 3, "compliance": 3, "dpa": 2, "legal": 1}
)

type candidate struct {
	index int
	url   string
	score int
	sales bool
}

func ranked(all []model.Link, indexes []int, pageType, finalHost string) []candidate {
	out := bestPerURL(all, indexes, pageType, finalHost)
	sort.SliceStable(out, func(a, b int) bool { return outranks(out[a], out[b], pageType) })
	return out
}

func bestPerURL(all []model.Link, indexes []int, pageType, finalHost string) []candidate {
	best := map[string]candidate{}
	var order []string
	for _, i := range indexes {
		link := all[i]
		c := candidate{index: i, url: link.URLNormalized, score: score(link, pageType, finalHost), sales: salesAnchor.MatchString(link.AnchorText)}
		prev, ok := best[c.url]
		if !ok {
			order = append(order, c.url)
		}
		if !ok || c.score > prev.score || (c.score == prev.score && prev.sales && !c.sales) {
			best[c.url] = c
		}
	}
	out := make([]candidate, 0, len(order))
	for _, u := range order {
		out = append(out, best[u])
	}
	return out
}

func outranks(a, b candidate, pageType string) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if pageType == model.PageContact && a.sales != b.sales {
		return !a.sales
	}
	return len(a.url) < len(b.url)
}

func score(link model.Link, pageType, finalHost string) int {
	return keywordScore(matchLink(link)[pageType], pageType) + regionScore(link.Region) + pathScore(link.URLNormalized, finalHost)
}

func keywordScore(tm *typeMatch, pageType string) int {
	if tm == nil {
		return 0
	}
	total := 0
	if tm.url {
		total += 3
	}
	if tm.anchor {
		total += 3
	}
	if pageType == model.PageTrust {
		total += trustTier(tm.keywords)
	}
	return total
}

func trustTier(keywords []string) int {
	tier := 0
	for _, k := range keywords {
		if trustTiers[k] > tier {
			tier = trustTiers[k]
		}
	}
	return tier
}

func regionScore(region string) int {
	switch region {
	case model.RegionHeader, model.RegionNav:
		return 2
	case model.RegionFooter:
		return 1
	}
	return 0
}

func pathScore(raw, finalHost string) int {
	parsed, err := url.Parse(raw)
	if err != nil {
		return 0
	}
	total := 0
	switch len(segmentsOf(parsed.Path)) {
	case 1:
		total += 2
	case 2:
		total++
	}
	if finalHost != "" && strings.EqualFold(parsed.Hostname(), finalHost) {
		total++
	}
	return total
}
