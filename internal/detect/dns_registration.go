package detect

import "github.com/simonbalfe/pagelode/internal/model"

const attrDomainAge = "domain_age"

var registrationRules = map[string]struct {
	rule       string
	confidence model.Confidence
}{
	"rdap":    {"domain_age.rdap_registration", model.ConfidenceHigh},
	"wayback": {"domain_age.wayback_first_capture", model.ConfidenceMedium},
}

func detectDomainAge(site model.Site, findings *Findings) {
	registration := site.Registration
	if registration == nil {
		findings.Unknown(attrDomainAge, "registration_not_found")
		return
	}
	source, ok := registrationRules[registration.Source]
	if !ok {
		findings.Unknown(attrDomainAge, "registration_not_found")
		return
	}
	date := registration.Date.UTC().Format(updateDateLayout)
	evidence := proof(source.rule, registration.URL, registration.Source+" "+registration.Domain+": "+registration.Date.UTC().Format("2006-01-02T15:04:05Z"), date)
	findings.Set(Finding{Attribute: attrDomainAge, Value: date, Confidence: source.confidence, Method: model.MethodCode, Evidence: []model.Proof{evidence}})
}
