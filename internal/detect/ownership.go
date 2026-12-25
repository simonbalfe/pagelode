package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

type ownershipRule struct {
	Cert       string
	Confidence model.Confidence
	Pattern    gatedRegexp
}

var ownershipRules = []ownershipRule{
	{"MBE", model.ConfidenceHigh, gated(`\bminority business enterprise\b|\bmbe[\s-]certified\b|\bcertified (minority[\s-]owned business|mbe)\b`)},
	{"NMSDC", model.ConfidenceHigh, gated(`\bnmsdc\b|\bnational minority supplier development council\b`)},
	{"M/WBE", model.ConfidenceMedium, gated(`\bm/wbe\b|\bmwbe\b`)},
	{"Minority-Owned", model.ConfidenceMedium, gated(`\bminority[\s-]owned( business)?\b`)},
	{"EDWOSB", model.ConfidenceHigh, gated(`\bedwosb\b|\beconomically disadvantaged women[\s-]owned small business\b`)},
	{"WOSB", model.ConfidenceHigh, gated(`\bwosb\b|\bwomen[\s-]owned small business\b`)},
	{"WBENC", model.ConfidenceHigh, gated(`\bwbenc\b|\bwomen's business enterprise national council\b`)},
	{"WBE", model.ConfidenceHigh, gated(`\bwbe[\s-]certified\b|\bcertified wbe\b`)},
	{"Women-Owned", model.ConfidenceMedium, gated(`\bwom[ae]n[\s-]owned\b`)},
	{"DBE", model.ConfidenceMedium, gated(`\bdbe[\s-](certified|certification|program|status|firm|enterprise)\b|\b(certified|registered)\s+dbe\b|\bdisadvantaged business enterprise\b`)},
	{"8(a)", model.ConfidenceMedium, gated(`\b(sba\s+)?8\(a\)\s+(certified|program|business|firm|contractor|participant|company)\b|\bcertified\s+8\(a\)`)},
	{"HUBZone", model.ConfidenceMedium, gated(`\bhubzone\b`)},
	{"SDVOSB", model.ConfidenceMedium, gated(`\bsdvosb\b|\bservice[\s-]disabled veteran[\s-]owned( small business)?\b`)},
	{"VOSB", model.ConfidenceMedium, gated(`\bvosb\b|\bveteran[\s-]owned small business\b`)},
	{"Veteran-Owned", model.ConfidenceMedium, gated(`\bveteran[\s-]owned\b`)},
}

var (
	ownershipBadge      = regexp.MustCompile(`\b(nmsdc|wbenc|wosb|edwosb|mbe|wbe|hubzone|sdvosb|vosb)\b|\bveteran owned\b|\bminority owned\b|\bwom[ae]n owned\b`)
	ownershipBadgeRules = []ownershipRule{
		{"MBE", model.ConfidenceHigh, gated(`\bmbe(?:$|[^\pL\pN-]|-(?:certified|certification|logo|badge|seal)\b)`)},
		{"WBE", model.ConfidenceHigh, gated(`\bwbe(?:$|[^\pL\pN-]|-(?:certified|certification|logo|badge|seal)\b)`)},
	}
	badgeOwnershipRules = append(append([]ownershipRule{}, ownershipRules...), ownershipBadgeRules...)
)

type ownershipMatches struct {
	certs      []string
	proofs     []model.Proof
	confidence model.Confidence
}

func detectOwnership(snapshot model.Snapshot, findings *Findings) {
	matches := ownershipMatches{confidence: model.ConfidenceMedium}
	for _, page := range sitePages(snapshot, model.PageHome, model.PageAbout) {
		if page.PageType == model.PageTeam {
			continue
		}
		url := pageURL(page)
		text, folded := pageText(page), foldedPageText(page)
		for _, rule := range ownershipRules {
			if hit, ok := findFolded(text, folded, rule.Pattern); ok {
				matches.add(rule, hitProof("ownership.text", url, hit))
			}
		}
		for _, item := range badges(page) {
			if !ownershipBadge.MatchString(item.Text) {
				continue
			}
			for _, rule := range badgeOwnershipRules {
				if rule.Pattern.MatchString(item.Text) {
					matches.add(rule, proof("ownership.badge", url, "badge: "+item.Text+" "+item.Src, strings.TrimRight(rule.Pattern.FindString(item.Text), " ,.;:|/\t")))
				}
			}
		}
	}
	if certs := dedupeStrings(matches.certs); len(certs) > 0 {
		findings.Set(Finding{Attribute: "ownership_certs", Value: certs, Confidence: matches.confidence, Method: model.MethodText, Evidence: matches.proofs})
	}
}

func (m *ownershipMatches) add(rule ownershipRule, evidence model.Proof) {
	m.certs = append(m.certs, rule.Cert)
	m.proofs = append(m.proofs, evidence)
	if rule.Confidence == model.ConfidenceHigh {
		m.confidence = model.ConfidenceHigh
	}
}
