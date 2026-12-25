package detect

import "github.com/simonbalfe/pagelode/internal/model"

var Detectors = []Detector{
	detectCrawlability,
	detectWidgets,
	detectDNS,
	detectSiteLanguages,
	detectLinkInventory,
	detectLastUpdate,
	detectCertifications,
	detectAwards,
	detectOwnership,
	detectReviews,
	detectMCP,
	detectDemo,
	detectFreeTrial,
	detectAIPrefilter,
	detectCryptoPrefilter,
	detectPricing,
	detectHQPhone,
	detectRegionSignals,
	detectCustomers,
	detectPartnerVendors,
}

func derive(snapshot model.Snapshot, findings *Findings) {
	deriveAIEnabled(findings)
	deriveWebsiteGaps(snapshot, findings)
	deriveSupportChannels(snapshot, findings)
	deriveSaaS(snapshot, findings)
}
