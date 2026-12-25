package detect

import (
	"fmt"

	"github.com/simonbalfe/pagelode/internal/model"
)

const attrAdLibraryAds = "ad_library_ads"

var (
	adTagSignatures = signatures(
		"google_ads", `\bgoogleadservices\.com/pagead/conversion|\bgoogleads\.g\.doubleclick\.net/pagead/viewthroughconversion|\baw-\d{6,}\b`,
		"meta", `\bconnect\.facebook\.net/[^"'\s]*/fbevents\.js|\bfbq\(\s*['"]init['"]|\bfacebook\.com/tr/?\?id=`,
		"linkedin", `\bsnap\.licdn\.com/li\.lms-analytics/insight|\b_linkedin_partner_id\b|\bpx\.ads\.linkedin\.com/collect`,
	)
	adTagTechnologies = map[string]string{
		"Google Ads Conversion Tracking": "google_ads",
		"Facebook Pixel":                 "meta",
		"Linkedin Insight Tag":           "linkedin",
	}
)

func detectAdTags(pages []model.Page, techs []techHit, findings *Findings) {
	var networks listTally
	for _, page := range pages {
		for _, hit := range matchSignatures(codeCorpus(page), adTagSignatures) {
			networks.add(hit.vendor, model.ConfidenceHigh, model.MethodCode, hit.proof("ad_pixels.tag_code", pageURL(page)))
		}
	}
	for _, hit := range techs {
		if network, ok := adTagTechnologies[hit.name]; ok {
			networks.add(network, model.ConfidenceHigh, model.MethodCode, techProof(hit))
		}
	}
	networks.set(findings, "ad_pixels")
}

func detectAdLibraries(site model.Site, findings *Findings) {
	if len(site.AdLibraries) == 0 {
		findings.Unknown(attrAdLibraryAds, "ad_library_not_checked")
		return
	}
	var libraries listTally
	failed := false
	for _, check := range site.AdLibraries {
		if check.Error != "" {
			failed = true
			continue
		}
		for _, ad := range check.Ads {
			snippet := fmt.Sprintf("%s ad %s, live since %s, links to %s", ad.PageName, ad.ID, ad.StartDate.Format("2006-01-02"), ad.LinkURL)
			libraries.add(check.Library, model.ConfidenceHigh, model.MethodCode, proof(attrAdLibraryAds+"."+check.Library+"_active", ad.URL, snippet, ad.LinkURL))
		}
	}
	if failed && len(libraries.values) == 0 {
		findings.Unknown(attrAdLibraryAds, "ad_library_failed")
		return
	}
	libraries.set(findings, attrAdLibraryAds)
}
