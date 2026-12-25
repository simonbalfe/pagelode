package detect

import "github.com/simonbalfe/pagelode/internal/model"

var saasSignals = []string{"has_free_trial", "has_api_docs", "has_comparison_pages", "offers_demo"}

var storePlatforms = []string{"is_shopify", "is_woocommerce"}

func deriveSaaS(snapshot model.Snapshot, findings *Findings) {
	login, ok := findings.Get("has_login")
	if !ok || !isTrue(login.Value) || !ownLogin(login.Evidence, companyDomain(snapshot)) {
		return
	}
	for _, platform := range storePlatforms {
		if store, found := findings.Get(platform); found && isTrue(store.Value) {
			return
		}
	}
	evidence := []model.Proof{saasProof("has_login", login)}
	for _, attribute := range saasSignals {
		if signal, found := findings.Get(attribute); found && isTrue(signal.Value) && len(signal.Evidence) > 0 {
			evidence = append(evidence, saasProof(attribute, signal))
		}
	}
	if len(evidence) > 1 {
		findings.Set(Finding{Attribute: "is_saas", Value: true, Confidence: model.ConfidenceMedium, Method: model.MethodDerived, Evidence: evidence})
	}
}

func ownLogin(evidence []model.Proof, domain string) bool {
	for _, item := range evidence {
		if host := registeredDomain(hostOf(item.URL)); host == domain || sameBrand(companyLabel(host), companyLabel(domain)) {
			return true
		}
	}
	return false
}

func sameBrand(a string, b string) bool {
	shorter := min(len(a), len(b))
	common := 0
	for common < shorter && a[common] == b[common] {
		common++
	}
	return common >= 4 && 2*common >= shorter
}

func saasProof(attribute string, signal Finding) model.Proof {
	return proof("saas.signals", signal.Evidence[0].URL, attribute+": "+signal.Evidence[0].Snippet, attribute)
}
