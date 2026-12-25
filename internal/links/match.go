package links

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

type typeMatch struct {
	url, anchor bool
	keywords    []string
}

func Match(all []model.Link) {
	matches, productGroups := matchInternal(all)
	for i, m := range matches {
		if m == nil {
			continue
		}
		dropFalsePositives(all[i], m, productGroups)
		recordMatch(&all[i], m)
	}
}

func matchInternal(all []model.Link) ([]map[string]*typeMatch, map[string]bool) {
	matches := make([]map[string]*typeMatch, len(all))
	productGroups := map[string]bool{}
	for i, link := range all {
		all[i].MatchedPageTypes, all[i].MatchSource, all[i].MatchedKeywords = nil, "", nil
		if !link.IsInternal {
			continue
		}
		matches[i] = matchLink(link)
		if _, ok := matches[i][model.PageProducts]; ok && link.MenuGroup != "" {
			productGroups[link.MenuGroup] = true
		}
	}
	return matches, productGroups
}

func matchLink(link model.Link) map[string]*typeMatch {
	tokens := pathTokens(link.URLNormalized)
	anchor := strings.ToLower(link.AnchorText)
	anchorOK := anchor != "" && len(strings.Fields(anchor)) <= 6 && link.Region != model.RegionSitemap
	out := map[string]*typeMatch{}
	for pageType, keywords := range Keywords {
		if m := matchKeywords(keywords, tokens, anchor, anchorOK); m.url || m.anchor {
			out[pageType] = m
		}
	}
	return out
}

func matchKeywords(keywords []string, tokens [][]string, anchor string, anchorOK bool) *typeMatch {
	m := &typeMatch{}
	for _, keyword := range keywords {
		urlHit := tokensMatch(tokens, keyword)
		anchorHit := anchorOK && anchorPatterns[keyword].MatchString(anchor)
		m.url = m.url || urlHit
		m.anchor = m.anchor || anchorHit
		if urlHit || anchorHit {
			m.keywords = append(m.keywords, keyword)
		}
	}
	return m
}

func recordMatch(link *model.Link, m map[string]*typeMatch) {
	types := orderedTypes(m)
	if len(types) == 0 {
		return
	}
	urlHit, anchorHit := false, false
	seen := map[string]bool{}
	for _, pageType := range types {
		tm := m[pageType]
		urlHit = urlHit || tm.url
		anchorHit = anchorHit || tm.anchor
		for _, k := range tm.keywords {
			if !seen[k] {
				seen[k] = true
				link.MatchedKeywords = append(link.MatchedKeywords, k)
			}
		}
	}
	link.MatchedPageTypes = types
	link.MatchSource = matchSource(urlHit, anchorHit)
}

func orderedTypes(m map[string]*typeMatch) []string {
	var types []string
	for _, pageType := range model.PageTypes {
		if _, ok := m[pageType]; ok {
			types = append(types, pageType)
		}
	}
	return types
}

func matchSource(urlHit, anchorHit bool) string {
	switch {
	case urlHit && anchorHit:
		return model.MatchBoth
	case urlHit:
		return model.MatchURL
	default:
		return model.MatchAnchor
	}
}
