package detect

import (
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	mailProviders = []struct {
		name string
		mx   []string
		spf  []string
	}{
		{"microsoft_365", []string{"mail.protection.outlook.com", "mx.microsoft"}, []string{"spf.protection.outlook.com"}},
		{"google_workspace", []string{"google.com", "googlemail.com"}, []string{"_spf.google.com"}},
		{"zoho", []string{"zoho.com", "zoho.eu", "zoho.in", "zoho.com.au", "zohomail.com"}, []string{"zoho.com", "zoho.eu", "zoho.in", "zoho.com.au"}},
		{"ionos", []string{"ionos.com", "ionos.de", "ionos.co.uk", "ionos.es", "ionos.fr", "ionos.it", "1and1.com", "1and1.co.uk", "kundenserver.de", "perfora.net"}, []string{"perfora.net", "ionos.com", "ionos.de"}},
		{"godaddy", []string{"secureserver.net"}, []string{"secureserver.net"}},
		{"hostinger", []string{"hostinger.com"}, []string{"hostinger.com"}},
		{"ovh", []string{"ovh.net"}, []string{"mx.ovh.com"}},
		{"namecheap", []string{"privateemail.com", "registrar-servers.com"}, []string{"privateemail.com", "registrar-servers.com"}},
		{"rackspace", []string{"emailsrvr.com"}, []string{"emailsrvr.com"}},
		{"proton", []string{"protonmail.ch"}, []string{"protonmail.ch"}},
		{"fastmail", []string{"messagingengine.com"}, []string{"messagingengine.com"}},
		{"yandex", []string{"yandex.net", "yandex.ru"}, []string{"yandex.net"}},
	}
	mailGateways = []suffixVendor{
		{"proofpoint", []string{"pphosted.com"}},
		{"proofpoint_essentials", []string{"ppe-hosted.com"}},
		{"mimecast", []string{"mimecast.com"}},
		{"barracuda", []string{"barracudanetworks.com"}},
		{"cisco", []string{"iphmx.com"}},
		{"broadcom", []string{"messagelabs.com"}},
		{"trend_micro", []string{"trendmicro.com", "trendmicro.eu"}},
		{"sophos", []string{"sophos.com"}},
		{"hornetsecurity", []string{"hornetsecurity.com"}},
		{"forcepoint", []string{"mailcontrol.com"}},
		{"spamtitan", []string{"spamtitan.com"}},
		{"spamexperts", []string{"spamexperts.com", "spamexperts.eu", "antispamcloud.com"}},
		{"cloudflare", []string{"mxrecord.io", "mxrecord.mx"}},
	}
	mailSenders = []suffixVendor{
		{"mailchimp", []string{"mcsv.net", "mandrillapp.com"}},
		{"sendgrid", []string{"sendgrid.net"}},
		{"mailgun", []string{"mailgun.org"}},
		{"amazon_ses", []string{"amazonses.com"}},
		{"hubspot", []string{"hubspotemail.net"}},
		{"mailjet", []string{"mailjet.com"}},
		{"brevo", []string{"sendinblue.com", "brevo.com"}},
		{"salesforce_marketing_cloud", []string{"exacttarget.com"}},
		{"salesforce", []string{"salesforce.com"}},
		{"zendesk", []string{"zendesk.com"}},
		{"postmark", []string{"mtasv.net"}},
		{"constant_contact", []string{"constantcontact.com"}},
		{"mailerlite", []string{"mlsend.com", "mailerlite.com"}},
		{"sparkpost", []string{"sparkpostmail.com"}},
		{"freshdesk", []string{"freshdesk.com", "freshemail.io"}},
		{"intercom", []string{"intercom.io"}},
	}
	dmarcPolicies = []string{"none", "quarantine", "reject"}
)

func detectEmailGateway(mail *model.MailDNS, findings *Findings) string {
	for _, host := range mail.MX {
		if vendor, suffix, ok := vendorForHost(host, mailGateways); ok {
			setDNS(findings, "email_security_gateway", vendor, dnsProof("email_gateway.mx_host", mail.Domain, "MX", "MX "+host, suffix))
			return vendor
		}
	}
	setDNS(findings, "email_security_gateway", "none", dnsProof("email_gateway.no_gateway_mx", mail.Domain, "MX", mxSummary(mail.MX), ""))
	return ""
}

func detectEmailProvider(mail *model.MailDNS, spf string, gateway string, findings *Findings) {
	if len(mail.MX) == 0 {
		setDNS(findings, "email_provider", "none", dnsProof("email_provider.no_mx", mail.Domain, "MX", "no MX records", ""))
		return
	}
	if gateway == "" {
		for _, host := range mail.MX {
			for _, provider := range mailProviders {
				for _, suffix := range provider.mx {
					if hostHasSuffix(host, suffix) {
						setDNS(findings, "email_provider", provider.name, dnsProof("email_provider.mx_host", mail.Domain, "MX", "MX "+host, suffix))
						return
					}
				}
			}
		}
	}
	for _, domain := range spfDomains(spf) {
		for _, provider := range mailProviders {
			for _, suffix := range provider.spf {
				if hostHasSuffix(domain, suffix) {
					setDNS(findings, "email_provider", provider.name, dnsProof("email_provider.spf_include", mail.Domain, "TXT", spf, domain))
					return
				}
			}
		}
	}
	setDNS(findings, "email_provider", "other", dnsProof("email_provider.unknown_mx", mail.Domain, "MX", mxSummary(mail.MX), ""))
}

func detectEmailSenders(mail *model.MailDNS, spf string, findings *Findings) {
	if spf == "" {
		setDNS(findings, "email_senders", []string{}, dnsProof("email_senders.no_spf", mail.Domain, "TXT", "no SPF record", ""))
		return
	}
	var senders []string
	var evidence []model.Proof
	for _, domain := range spfDomains(spf) {
		vendor, _, ok := vendorForHost(domain, mailSenders)
		if !ok || slices.Contains(senders, vendor) {
			continue
		}
		senders = append(senders, vendor)
		evidence = append(evidence, dnsProof("email_senders.spf_include", mail.Domain, "TXT", spf, domain))
	}
	if len(senders) == 0 {
		setDNS(findings, "email_senders", []string{}, dnsProof("email_senders.no_known_sender", mail.Domain, "TXT", spf, ""))
		return
	}
	slices.Sort(senders)
	setDNS(findings, "email_senders", senders, evidence...)
}

func detectDMARC(mail *model.MailDNS, findings *Findings) {
	for _, record := range mail.DMARC {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(record)), "v=dmarc1") {
			continue
		}
		policy, matched := "invalid", strings.TrimSpace(record)
		for tag := range strings.SplitSeq(record, ";") {
			key, value, _ := strings.Cut(strings.TrimSpace(tag), "=")
			if !strings.EqualFold(strings.TrimSpace(key), "p") {
				continue
			}
			matched = strings.TrimSpace(tag)
			if slices.Contains(dmarcPolicies, strings.ToLower(strings.TrimSpace(value))) {
				policy = strings.ToLower(strings.TrimSpace(value))
			}
		}
		setDNS(findings, "dmarc_policy", policy, dnsProof("dmarc.policy_tag", "_dmarc."+mail.Domain, "TXT", record, matched))
		return
	}
	setDNS(findings, "dmarc_policy", "missing", dnsProof("dmarc.no_record", "_dmarc."+mail.Domain, "TXT", "no DMARC record", ""))
}

func mxSummary(hosts []string) string {
	if len(hosts) == 0 {
		return "no MX records"
	}
	return "MX " + strings.Join(hosts, ", ")
}
