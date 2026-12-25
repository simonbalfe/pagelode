package detect

import (
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	industryHeadingNoise = regexp.MustCompile(`(?i)\b(industr\w*|serve|serving|why|how|what|who|our|we|you|your|get|start|started|contact|learn|more|trusted|customers?|clients?|partners?|ready|talk|demo|latest|resources|news|blog|about|platform|features?|benefits?|case stud\w*|testimonials?|faqs?|pricing|help|support|join|sign|subscribe|newsletter|follow|connect|discover|explore|see|book|schedule|request|results|success|stories|insights|overview|menu|search|copyright|privacy|terms|cookies?|all|the|and more)\b|[?!:©]`)
	facetNoise           = regexp.MustCompile(`(?i)^(all|all industries|industry|industries|sector|sectors|vertical|verticals|filter|filters|filter by|filter by industry|select|select industry|choose|clear|clear all|reset|apply|show more|show less|view all|see all|more|less|any|none|\d+)$`)
	industryPrefixes     = map[string]bool{"industries": true, "industry": true, "sectors": true, "sector": true, "verticals": true, "vertical": true, "who-we-serve": true}
	facetAttributes      = []string{"class", "id", "name", "aria-label", "data-filter", "data-facet", "data-taxonomy", "data-filter-group", "data-type"}
)

func industryFacets(page model.Page) []string {
	var labels []string
	document(page).Find("*").Each(func(_ int, selection *goquery.Selection) {
		if !industryFilter(selection) || len(blockText(selection)) > 3000 {
			return
		}
		selection.Find("option, label, li, button, a").Each(func(_ int, item *goquery.Selection) {
			if item.Find("li, button, a, label").Length() > 0 && goquery.NodeName(item) == "li" {
				return
			}
			labels = append(labels, facetLabel(blockText(item))...)
		})
		switch goquery.NodeName(selection) {
		case "option", "button", "a":
			labels = append(labels, facetLabel(blockText(selection))...)
		}
	})
	return dedupeStrings(labels)
}

func industryFilter(selection *goquery.Selection) bool {
	for _, name := range facetAttributes {
		value := lowerAttr(selection, name)
		if strings.Contains(value, "industr") || strings.Contains(value, "sector") || strings.Contains(value, "vertical") {
			return true
		}
	}
	if goquery.NodeName(selection) != "select" {
		return false
	}
	first := normalize(selection.Find("option").First().Text())
	return strings.Contains(first, "industr") || strings.Contains(first, "sector")
}

func facetLabel(text string) []string {
	text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), "0123456789() "))
	count := len(strings.Fields(text))
	if count == 0 || count > 5 || len(text) > 40 || facetNoise.MatchString(normalize(text)) {
		return nil
	}
	return []string{text}
}

func industryPageNames(page model.Page) []string {
	doc := document(page)
	scope := doc.Find("main")
	if scope.Length() == 0 {
		scope = doc.Find("body")
	}
	var names []string
	scope.Find("h2, h3").Each(func(_ int, heading *goquery.Selection) {
		if heading.Closest("header, nav, footer, [role=navigation], [role=banner], [role=contentinfo]").Length() > 0 {
			return
		}
		text := strings.TrimSpace(blockText(heading))
		count := len(strings.Fields(text))
		if count == 0 || count > 5 || len(text) > 40 || industryHeadingNoise.MatchString(text) {
			return
		}
		names = append(names, text)
	})
	return dedupeStrings(names)
}

func industryLinkNames(links []model.Link) []string {
	var names []string
	for _, link := range links {
		if !link.IsInternal {
			continue
		}
		segments := pathSegments(linkURL(link))
		if len(segments) != 2 {
			continue
		}
		if !industryPrefixes[segments[0]] && !(segments[0] == "solutions" && slices.Contains(link.MatchedPageTypes, model.PageIndustries)) {
			continue
		}
		anchor := strings.TrimSpace(spaces.ReplaceAllString(link.AnchorText, " "))
		count := len(strings.Fields(anchor))
		if count > 0 && count <= 5 && len(anchor) <= 40 && !industryHeadingNoise.MatchString(anchor) {
			names = append(names, anchor)
			continue
		}
		names = append(names, humanizeSlug(segments[1]))
	}
	return dedupeStrings(names)
}

func humanizeSlug(slug string) string {
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' || r == '+' || r == '.' })
	for i, part := range parts {
		if part == "and" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}
