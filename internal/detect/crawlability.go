package detect

import "github.com/simonbalfe/pagelode/internal/model"

func detectCrawlability(snapshot model.Snapshot, findings *Findings) {
	copyPhaseOne(snapshot.Site, findings)
}

func copyPhaseOne(site model.Site, findings *Findings) {
	copyBool(site, findings, "is_live", site.IsLive, "is_live")
	copyText(site, findings, "final_domain", site.FinalDomain, "redirect_type")
	copyBool(site, findings, "is_parked_domain", site.IsParkedDomain, "is_parked_domain")
}

func copyBool(site model.Site, findings *Findings, attribute string, value *bool, source string) {
	if value == nil {
		findings.Unknown(attribute, "triage_undetermined")
		return
	}
	confidence, method, proofs := phaseOneEvidence(site, source)
	findings.Set(Finding{Attribute: attribute, Value: *value, Confidence: confidence, Method: method, Evidence: proofs})
}

func copyText(site model.Site, findings *Findings, attribute string, value string, source string) {
	if value == "" {
		return
	}
	confidence, method, proofs := phaseOneEvidence(site, source)
	findings.Set(Finding{Attribute: attribute, Value: value, Confidence: confidence, Method: method, Evidence: proofs})
}

func phaseOneEvidence(site model.Site, attribute string) (model.Confidence, model.Method, []model.Proof) {
	for _, evidence := range site.Evidence {
		if evidence.Attribute != attribute {
			continue
		}
		confidence, method := evidence.Confidence, evidence.Method
		if confidence == "" {
			confidence = model.ConfidenceHigh
		}
		if method == "" {
			method = model.MethodCode
		}
		return confidence, method, evidence.Evidence
	}
	target := site.FinalURL
	if target == "" {
		target = site.Website
	}
	return model.ConfidenceHigh, model.MethodCode, []model.Proof{proof("triage.result", target, "phase 1 triage", "")}
}
