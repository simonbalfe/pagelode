package detect

import (
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	verificationTokens = []struct{ vendor, prefix string }{
		{"google", "google-site-verification="},
		{"microsoft", "ms="},
		{"meta", "facebook-domain-verification="},
		{"apple", "apple-domain-verification="},
		{"atlassian", "atlassian-domain-verification="},
		{"docusign", "docusign="},
		{"adobe", "adobe-idp-site-verification="},
		{"stripe", "stripe-verification="},
		{"zoom", "zoom_verify_"},
		{"slack", "slack-domain-verification="},
		{"openai", "openai-domain-verification="},
		{"anthropic", "anthropic-domain-verification"},
		{"brevo", "brevo-code:"},
		{"brevo", "sendinblue-code:"},
		{"zoho", "zoho-verification="},
	}
	dnsProviders = []suffixVendor{
		{"godaddy", []string{"domaincontrol.com"}},
		{"cloudflare", []string{"ns.cloudflare.com"}},
		{"wix", []string{"wixdns.net"}},
		{"ionos", []string{"ui-dns.com", "ui-dns.de", "ui-dns.org", "ui-dns.biz"}},
		{"google_cloud_dns", []string{"googledomains.com"}},
		{"hostinger", []string{"dns-parking.com"}},
		{"bluehost", []string{"bluehost.com"}},
		{"siteground", []string{"siteground.net"}},
		{"ovh", []string{"ovh.net"}},
		{"squarespace", []string{"squarespacedns.com"}},
		{"namecheap", []string{"registrar-servers.com"}},
		{"digitalocean", []string{"digitalocean.com"}},
		{"ns1", []string{"nsone.net"}},
		{"akamai", []string{"akam.net"}},
	}
)

func detectDomainVerifications(mail *model.MailDNS, findings *Findings) {
	var vendors []string
	var evidence []model.Proof
	for _, record := range mail.TXT {
		lower := strings.ToLower(strings.TrimSpace(record))
		for _, token := range verificationTokens {
			if !strings.HasPrefix(lower, token.prefix) || slices.Contains(vendors, token.vendor) {
				continue
			}
			vendors = append(vendors, token.vendor)
			evidence = append(evidence, dnsProof("domain_verifications.txt_token", mail.Domain, "TXT", record, token.prefix))
		}
	}
	if len(vendors) == 0 {
		setDNS(findings, "domain_verifications", []string{}, dnsProof("domain_verifications.no_token", mail.Domain, "TXT", "no known verification tokens", ""))
		return
	}
	slices.Sort(vendors)
	setDNS(findings, "domain_verifications", vendors, evidence...)
}

func detectDNSProvider(site model.Site, findings *Findings) {
	if len(site.NameServers) == 0 {
		findings.Unknown("dns_provider", "no_nameservers")
		return
	}
	domain := site.Website
	for _, server := range site.NameServers {
		if vendor, suffix, ok := vendorForHost(server, dnsProviders); ok {
			setDNS(findings, "dns_provider", vendor, dnsProof("dns_provider.nameserver", domain, "NS", "NS "+server, suffix))
			return
		}
		if strings.Contains(server, ".awsdns-") {
			setDNS(findings, "dns_provider", "route_53", dnsProof("dns_provider.nameserver", domain, "NS", "NS "+server, "awsdns-"))
			return
		}
		if strings.Contains(server, ".azure-dns.") {
			setDNS(findings, "dns_provider", "azure", dnsProof("dns_provider.nameserver", domain, "NS", "NS "+server, "azure-dns"))
			return
		}
	}
	setDNS(findings, "dns_provider", "other", dnsProof("dns_provider.unknown_nameserver", domain, "NS", "NS "+strings.Join(site.NameServers, ", "), ""))
}
