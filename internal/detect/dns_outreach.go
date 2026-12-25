package detect

import (
	"github.com/simonbalfe/pagelode/internal/model"
)

const attrRunsColdEmail = "runs_cold_email"

var outreachSenders = []suffixVendor{
	{"reply_io", []string{"spf.reply.io", "_spf.reply.io"}},
	{"woodpecker", []string{"spf.woodpecker.co"}},
	{"klenty", []string{"spf.klenty.com"}},
	{"mixmax", []string{"_spf.mixmax.com"}},
	{"yesware", []string{"_spf-a.yesware.com", "_spf-b.yesware.com"}},
}

func detectColdEmail(mail *model.MailDNS, spf string, findings *Findings) {
	for _, domain := range spfDomains(spf) {
		if vendor, suffix, ok := vendorForHost(domain, outreachSenders); ok {
			setDNS(findings, attrRunsColdEmail, true, dnsProof("cold_email.spf_include", mail.Domain, "TXT", vendor+": "+spf, suffix))
			return
		}
	}
	findings.Set(Finding{
		Attribute:  attrRunsColdEmail,
		Value:      false,
		Confidence: model.ConfidenceMedium,
		Method:     model.MethodCode,
		Evidence:   []model.Proof{dnsProof("cold_email.no_known_tool", mail.Domain, "TXT", spfOrNone(spf), "")},
	})
}

func spfOrNone(spf string) string {
	if spf == "" {
		return "no SPF record"
	}
	return spf
}
