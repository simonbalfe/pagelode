package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

const FindingIndustryLabels = "industry_labels"

func detectCustomers(snapshot model.Snapshot, findings *Findings) {
	detectCustomerNames(snapshot, findings)
	if labels, proofs := industrySources(snapshot); len(labels) > 0 {
		findings.Set(Finding{Attribute: FindingIndustryLabels, Value: labels, Confidence: model.ConfidenceMedium, Method: model.MethodCode, Evidence: proofs})
	}
}

func industrySources(snapshot model.Snapshot) ([]string, []model.Proof) {
	var labels []string
	var proofs []model.Proof
	for _, page := range sitePages(snapshot, model.PageCaseStudies) {
		if facets := industryFacets(page); len(facets) > 0 {
			labels = append(labels, facets...)
			proofs = append(proofs, proof("industries.case_study_filter", pageURL(page), "industry filter: "+strings.Join(facets, ", "), ""))
		}
	}
	for _, page := range sitePages(snapshot, model.PageIndustries) {
		if names := industryPageNames(page); len(names) > 0 {
			labels = append(labels, names...)
			proofs = append(proofs, proof("industries.page_headings", pageURL(page), "industries page headings: "+strings.Join(names, ", "), ""))
		}
	}
	if names := industryLinkNames(snapshot.Links); len(names) > 0 {
		labels = append(labels, names...)
		proofs = append(proofs, proof("industries.links", snapshot.Site.FinalURL, "industry links: "+strings.Join(names, ", "), ""))
	}
	return dedupeStrings(labels), proofs
}
