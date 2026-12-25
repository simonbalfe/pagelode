package detect

import (
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
)

var requiredPages = map[string][]string{
	"has_subscriptions": {model.PagePricing, model.PageHome},
	"has_free_trial":    {model.PageHome, model.PageProducts, model.PagePricing},
	"has_mcp":           {model.PageHome, model.PageProducts, model.PageIntegrations},
	"is_ai_native":      {model.PageHome, model.PageProducts},
	"is_ai_enabled":     {model.PageHome, model.PageProducts},
	"certs":             {model.PageHome, model.PageAbout, model.PagePricing, model.PageProducts, model.PageTrust},
	"awards":            {model.PageHome, model.PageAbout},
	"ownership_certs":   {model.PageHome, model.PageAbout},
}

const (
	reasonRequiredPage = "required_page_not_fetched"
	reasonSiteTimeout  = "site_timeout"
)

func assemble(snapshot model.Snapshot, findings *Findings, now time.Time) Result {
	present := presentPageTypes(snapshot)
	pageTypes := pageTypesByURL(snapshot)
	row := map[string]any{
		"company_id":       snapshot.Site.CompanyID,
		"crawl_id":         snapshot.Site.CrawlID,
		"detected_at":      now,
		"detector_version": Version,
	}
	var evidence []model.Evidence
	for _, attribute := range Attributes {
		if finding, ok := findings.values[attribute.Name]; ok {
			row[attribute.Name] = finding.Value
			evidence = append(evidence, evidenceRow(snapshot.Site, finding, pageTypes, now))
			continue
		}
		reason, unknown := findings.unknown[attribute.Name]
		triState := attribute.Kind == Bool || attribute.Kind == List
		if !unknown && (!triState || determinable(present, attribute.Name)) {
			row[attribute.Name] = missing(attribute)
			continue
		}
		if !unknown {
			reason = absentReason(snapshot.Site)
		}
		row[attribute.Name] = nil
		evidence = append(evidence, nullRow(snapshot.Site, attribute.Name, reason, now))
	}
	return Result{Row: row, Evidence: evidence}
}

func presentPageTypes(snapshot model.Snapshot) map[string]bool {
	present := map[string]bool{}
	for _, page := range snapshot.Pages {
		if !fetched(page) {
			continue
		}
		present[page.PageType] = true
		for _, pageType := range page.PageTypes {
			present[pageType] = true
		}
	}
	return present
}

func pageTypesByURL(snapshot model.Snapshot) map[string]string {
	types := map[string]string{}
	for _, page := range snapshot.Pages {
		for _, address := range pageURLs(page) {
			if types[address] == "" {
				types[address] = page.PageType
			}
		}
	}
	return types
}

func evidenceRow(site model.Site, finding Finding, pageTypes map[string]string, now time.Time) model.Evidence {
	proofs := make([]model.Proof, len(finding.Evidence))
	for i, item := range finding.Evidence {
		if item.SourcePageType == "" && item.Region == "" {
			item.SourcePageType = pageTypes[item.URL]
		}
		proofs[i] = item
	}
	return model.Evidence{
		CompanyID:       site.CompanyID,
		Attribute:       finding.Attribute,
		CrawlID:         site.CrawlID,
		Confidence:      finding.Confidence,
		Method:          finding.Method,
		Evidence:        proofs,
		DetectorVersion: Version,
		ComputedAt:      now,
	}
}

func nullRow(site model.Site, attribute string, reason string, now time.Time) model.Evidence {
	return model.Evidence{
		CompanyID:       site.CompanyID,
		Attribute:       attribute,
		CrawlID:         site.CrawlID,
		Evidence:        []model.Proof{},
		NullReason:      reason,
		DetectorVersion: Version,
		ComputedAt:      now,
	}
}

func absentReason(site model.Site) string {
	if site.SiteTimeout {
		return reasonSiteTimeout
	}
	return reasonRequiredPage
}

func missing(attribute Attribute) any {
	switch attribute.Kind {
	case Bool:
		return false
	case List:
		return []string{}
	}
	return nil
}

func determinable(present map[string]bool, attribute string) bool {
	pages, ok := requiredPages[attribute]
	if !ok {
		pages = []string{model.PageHome}
	}
	for _, pageType := range pages {
		if present[pageType] {
			return true
		}
	}
	return false
}
