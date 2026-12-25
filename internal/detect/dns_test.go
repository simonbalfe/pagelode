package detect

import (
	"slices"
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func dnsFindings(mail *model.MailDNS, nameServers ...string) *Findings {
	findings := NewFindings()
	detectDNS(model.Snapshot{Site: model.Site{Website: "example.com", NameServers: nameServers, MailDNS: mail}}, findings)
	return findings
}

func TestDNSGatewayHidesProviderUntilSPF(t *testing.T) {
	findings := dnsFindings(&model.MailDNS{
		Domain: "example.com",
		MX:     []string{"mx1-us1.ppe-hosted.com"},
		TXT:    []string{"v=spf1 include:spf.protection.outlook.com include:sendgrid.net include:_spf.example.net ~all", "MS=ms12345678", "google-site-verification=abc"},
		DMARC:  []string{"v=DMARC1; p=quarantine; rua=mailto:dmarc@example.com"},
	}, "ns-12.awsdns-34.org")
	cases := map[string]any{
		"email_security_gateway": "proofpoint_essentials",
		"email_provider":         "microsoft_365",
		"dmarc_policy":           "quarantine",
		"dns_provider":           "route_53",
	}
	for attribute, want := range cases {
		if got := value(t, findings, attribute); got != want {
			t.Errorf("%s = %v, want %v", attribute, got, want)
		}
	}
	if got := value(t, findings, "email_senders"); !slices.Equal(got.([]string), []string{"sendgrid"}) {
		t.Errorf("email_senders = %v", got)
	}
	if got := value(t, findings, "domain_verifications"); !slices.Equal(got.([]string), []string{"google", "microsoft"}) {
		t.Errorf("domain_verifications = %v", got)
	}
}

func TestDNSNoMailRecords(t *testing.T) {
	findings := dnsFindings(&model.MailDNS{Domain: "example.com"})
	cases := map[string]any{"email_provider": "none", "email_security_gateway": "none", "dmarc_policy": "missing"}
	for attribute, want := range cases {
		if got := value(t, findings, attribute); got != want {
			t.Errorf("%s = %v, want %v", attribute, got, want)
		}
	}
	if got := value(t, findings, "email_senders"); len(got.([]string)) != 0 {
		t.Errorf("email_senders = %v", got)
	}
}

func TestDNSNotCheckedStaysUnknown(t *testing.T) {
	findings := dnsFindings(nil)
	if _, ok := findings.Get("email_provider"); ok {
		t.Fatal("email_provider set without a DNS lookup")
	}
	if findings.unknown["email_provider"] != "dns_not_checked" {
		t.Errorf("null reason = %q", findings.unknown["email_provider"])
	}
}
