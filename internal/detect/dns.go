package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var mailAttributes = []string{"email_provider", "email_security_gateway", "email_senders", "dmarc_policy", "domain_verifications", attrRunsColdEmail}

type suffixVendor struct {
	name     string
	suffixes []string
}

func detectDNS(snapshot model.Snapshot, findings *Findings) {
	detectDNSProvider(snapshot.Site, findings)
	detectDomainAge(snapshot.Site, findings)
	mail := snapshot.Site.MailDNS
	if mail == nil {
		findings.unknownAll("dns_not_checked", mailAttributes...)
		return
	}
	spf := spfRecord(mail.TXT)
	gateway := detectEmailGateway(mail, findings)
	detectEmailProvider(mail, spf, gateway, findings)
	detectEmailSenders(mail, spf, findings)
	detectDMARC(mail, findings)
	detectDomainVerifications(mail, findings)
	detectColdEmail(mail, spf, findings)
}

func dnsProof(rule string, domain string, record string, snippet string, matched string) model.Proof {
	return proof(rule, "dns:"+record+" "+domain, snippet, matched)
}

func setDNS(findings *Findings, attribute string, value any, evidence ...model.Proof) {
	findings.Set(Finding{Attribute: attribute, Value: value, Confidence: model.ConfidenceHigh, Method: model.MethodCode, Evidence: evidence})
}

func hostHasSuffix(host string, suffix string) bool {
	return host == suffix || strings.HasSuffix(host, "."+suffix)
}

func vendorForHost(host string, vendors []suffixVendor) (string, string, bool) {
	for _, vendor := range vendors {
		for _, suffix := range vendor.suffixes {
			if hostHasSuffix(host, suffix) {
				return vendor.name, suffix, true
			}
		}
	}
	return "", "", false
}

func spfRecord(txt []string) string {
	for _, record := range txt {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(record)), "v=spf1") {
			return record
		}
	}
	return ""
}

func spfDomains(record string) []string {
	var domains []string
	for _, term := range strings.Fields(strings.ToLower(record)) {
		term = strings.TrimLeft(term, "+?~-")
		if value, ok := strings.CutPrefix(term, "include:"); ok {
			domains = append(domains, strings.TrimSuffix(value, "."))
		} else if value, ok := strings.CutPrefix(term, "redirect="); ok {
			domains = append(domains, strings.TrimSuffix(value, "."))
		}
	}
	return domains
}
