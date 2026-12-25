package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	relevantRules      = []linkRule{blogRule, knowledgeRule, careersRule, apiRule, esgRule, dpaRule, programRule, loginRule, ticketRule, bookingCTARule}
	relevantSignatures = [][]signature{atsSignatures, newsletterVendors, bookingSignatures}
	relevantNeedles    = []string{"bcorporation.net", "calendly.com/", "chilipiper.com"}
)

func RelevantLink(link model.Link, finalDomain string) bool {
	if contactLink(link) {
		return true
	}
	domain := registeredDomain(finalDomain)
	target := strings.ToLower(linkURL(link))
	return matchesRelevantRule(link, domain) || relevantVendor(target) || relevantHost(link, target) || relevantTarget(link, domain, target)
}

func matchesRelevantRule(link model.Link, domain string) bool {
	for _, rule := range relevantRules {
		if _, _, ok := rule.match(link, domain); ok {
			return true
		}
	}
	return false
}

func relevantVendor(target string) bool {
	for _, list := range relevantSignatures {
		if len(matchSignatures(target, list)) > 0 {
			return true
		}
	}
	for _, needle := range relevantNeedles {
		if containsBounded(target, needle) {
			return true
		}
	}
	for _, vendor := range reviewVendors {
		for _, needle := range vendor.Needles {
			if containsBounded(target, needle) {
				return true
			}
		}
	}
	return false
}

func relevantHost(link model.Link, target string) bool {
	if mcpRepo(target) {
		return true
	}
	return link.Region == model.RegionSitemap && storyPath.MatchString(target)
}

func relevantTarget(link model.Link, domain string, target string) bool {
	anchor := linkAnchor(link)
	return blogExternal.MatchString(target) || youtubeChannel.MatchString(target) ||
		iosApp.MatchString(target) || androidApp.MatchString(target) || appLinks.MatchString(target) ||
		mcpPath(target) || demoSlug(target) ||
		appAnchors.MatchString(anchor) ||
		demoText.MatchString(anchor) || signupAnchors.MatchString(anchor) || ownLink(link, domain) && pathUnder(linkURLPath(link), "/news", "/docs")
}
