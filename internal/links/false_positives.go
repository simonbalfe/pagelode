package links

import (
	"regexp"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	customerAccess = regexp.MustCompile(`(?i)\b(login|log in|sign in|signin|portal|support)\b`)
	nonWord        = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

func dropFalsePositives(link model.Link, m map[string]*typeMatch, productGroups map[string]bool) {
	anchor := strings.ToLower(link.AnchorText)
	dropBodyCompany(link, m)
	dropProductMenuTeam(link, m, anchor, productGroups)
	dropCustomerAccess(link, m, anchor)
	dropIntegrationOverlaps(link, m)
	dropSubscribe(m, anchor)
}

func dropBodyCompany(link model.Link, m map[string]*typeMatch) {
	about, ok := m[model.PageAbout]
	if ok && onlyKeywords(about, "company") && link.Region != model.RegionHeader && link.Region != model.RegionNav && link.Region != model.RegionFooter {
		delete(m, model.PageAbout)
	}
}

func dropProductMenuTeam(link model.Link, m map[string]*typeMatch, anchor string, productGroups map[string]bool) {
	team, ok := m[model.PageTeam]
	if ok && link.MenuGroup != "" && productGroups[link.MenuGroup] && onlyKeywords(team, "team", "people", "our team", "our people") && extraWords(anchor, team.keywords) {
		delete(m, model.PageTeam)
	}
}

func dropCustomerAccess(link model.Link, m map[string]*typeMatch, anchor string) {
	if _, ok := m[model.PageCaseStudies]; ok && (customerAccess.MatchString(anchor) || customerAccess.MatchString(pathText(link.URLNormalized))) {
		delete(m, model.PageCaseStudies)
	}
}

func dropIntegrationOverlaps(link model.Link, m map[string]*typeMatch) {
	integ, ok := m[model.PageIntegrations]
	if !ok {
		return
	}
	if slices.Contains(integ.keywords, "technology partners") {
		delete(m, model.PagePartners)
	}
	if onlyKeywords(integ, "apps") && !integ.anchor && link.Region != model.RegionNav {
		delete(m, model.PageIntegrations)
	}
}

func dropSubscribe(m map[string]*typeMatch, anchor string) {
	if pricing, ok := m[model.PagePricing]; ok && !pricing.url && strings.TrimSpace(anchor) == "subscribe" {
		delete(m, model.PagePricing)
	}
}

func onlyKeywords(m *typeMatch, allowed ...string) bool {
	for _, k := range m.keywords {
		if !slices.Contains(allowed, k) {
			return false
		}
	}
	return true
}

func extraWords(anchor string, keywords []string) bool {
	rest := anchor
	for _, k := range keywords {
		rest = anchorPatterns[k].ReplaceAllString(rest, " ")
	}
	return strings.TrimSpace(nonWord.ReplaceAllString(rest, " ")) != ""
}
