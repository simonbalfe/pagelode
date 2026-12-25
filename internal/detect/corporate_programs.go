package detect

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	programRule = linkRule{
		name:  "programs",
		paths: []string{"/affiliate", "/affiliates", "/referral", "/referrals", "/refer", "/resellers", "/reseller", "/affiliate-program", "/referral-program", "/become-a-reseller", "/become-a-distributor", "/channel-program", "/programa-de-canais", "/afiliados", "/revendedores", "/seja-uma-revenda", "/seja-um-revendedor", "/refer-a-friend", "/referral-rewards", "/partner-program", "/partnerprogramm", "/become-a-partner", "/freunde-werben", "/become-a-dealer", "/dealer-application", "/programa-de-afiliados", "/programme-affiliation", "/affiliate-programme"},
		urls:  regexp.MustCompile(`\bpartnerstack\.com|(?:^|[\s/.@])impact\.com\b|\bshareasale\.com|\brewardful\.com|\bgetrewardful\.com|\bfirstpromoter\.com|\btapfiliate\.com|\brefersion\.com|\breferralcandy\.com|\bfriendbuy\.com`),
	}
	ambiguousProgramPaths = map[string]bool{"/affiliates": true, "/referrals": true}
	programTerms          = words("program", "programme", "programm", "programa", "programma", "earn", "commission", "commissions", "refer a friend", "join", "become", "rewards", "partner")
	programLegalPath      = regexp.MustCompile(`(?i)privacy|policy|policies|terms|disclosure|disclaimer|legal`)
	programDisclosure     = regexp.MustCompile(`(?i)\b(disclosure|disclaimer)\b`)
	partnerVendors        = []struct {
		Name    string
		Needles []string
	}{
		{"PartnerStack", []string{"partnerstack.com", "partnerstack"}},
		{"impact.com", []string{"//impact.com", ".impact.com", "impactradius", "sjv.io"}},
		{"Crossbeam", []string{"crossbeam.com"}},
		{"Impartner", []string{"impartner.com", "impartner"}},
		{"Allbound", []string{"allbound.com", "allbound"}},
	}
)

func (inv inventory) programs() {
	var result tally
	legal := legalProgramPages(inv.snapshot.Links)
	for _, link := range inv.snapshot.Links {
		if confidence, hit, ok := programRule.match(link, inv.domain); ok && confidence == model.ConfidenceHigh && !legal[urlKey(linkURL(link))] && inv.programConfirmed(link, hit) {
			result.add(confidence, model.MethodLink, programRule.proof(link, hit))
		}
	}
	result.set(inv.findings, "has_affiliate_referral_reseller_program")
}

func (inv inventory) programConfirmed(link model.Link, hit linkHit) bool {
	if !ambiguousProgramPaths[hit.matched] {
		return true
	}
	if programTerms.MatchString(linkAnchor(link)) {
		return true
	}
	if page, ok := inv.linkedPage(link); ok {
		return programTerms.MatchString(normalize(page.Title)) || programTerms.MatchString(pageHeading(page))
	}
	return false
}

func legalProgramPages(links []model.Link) map[string]bool {
	legal := map[string]bool{}
	for _, link := range links {
		if programDisclosure.MatchString(linkAnchor(link)) || programLegalPath.MatchString(linkURLPath(link)) {
			legal[urlKey(linkURL(link))] = true
		}
	}
	return legal
}

func detectPartnerVendors(snapshot model.Snapshot, findings *Findings) {
	var proofs []model.Proof
	for _, page := range sitePages(snapshot, model.PagePartners) {
		list := assets(page)
		for _, vendor := range partnerVendors {
			item, ok := assetMatch(list, vendor.Needles...)
			if !ok || item.Kind == "class" {
				continue
			}
			proofs = append(proofs, proof("programs.vendor_asset", pageURL(page), vendor.Name+": "+item.Value, item.Value))
		}
	}
	if len(proofs) > 0 {
		setTrue(findings, "has_affiliate_referral_reseller_program", model.ConfidenceHigh, model.MethodCode, proofs...)
	}
}
