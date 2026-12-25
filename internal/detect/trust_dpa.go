package detect

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	dpaRule = linkRule{
		name:       "dpa",
		subdomains: []string{"trust"},
		paths:      []string{"/dpa", "/legal/dpa", "/data-processing", "/data-processing-agreement", "/data-processing-addendum"},
		urls:       regexp.MustCompile(`\.safebase\.io\b|\bapp\.vanta\.com/[^?#]*trust|\btrust\.drata\.com|\bdrata\.com/[^?#]*trust|\bwhistic\.com`),
		anchors:    words("dpa", "data processing agreement", "data processing addendum"),
		denyAnchor: words("data protection act"),
	}
	trustPortalTerms = words("trust center", "trust centre", "trust portal", "security", "compliance", "soc 2", "soc2", "iso 27001", "subprocessors", "sub-processors", "gdpr", "dpa", "data processing")
)

func (inv inventory) dpa() {
	result := tally{}
	for _, link := range inv.snapshot.Links {
		confidence, hit, ok := dpaRule.match(link, inv.domain)
		if !ok || hit.kind == "subdomain" && !inv.trustPortal(link) {
			continue
		}
		result.add(confidence, model.MethodLink, dpaRule.proof(link, hit))
	}
	result.set(inv.findings, "has_dpa")
}

func (inv inventory) trustPortal(link model.Link) bool {
	if trustPortalTerms.MatchString(linkAnchor(link)) {
		return true
	}
	if page, ok := inv.linkedPage(link); ok {
		return trustPortalTerms.MatchString(normalize(page.Title)) || trustPortalTerms.MatchString(pageHeading(page))
	}
	return false
}
