package detect

import (
	"net/url"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

func hostOf(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

func registeredDomain(host string) string {
	return links.RegisteredDomain(host)
}

func scopeHostedLinks(snapshot model.Snapshot) model.Snapshot {
	domain := companyDomain(snapshot)
	if !links.HostedPlatformSite(domain) {
		return snapshot
	}
	scoped := slices.Clone(snapshot.Links)
	for index := range scoped {
		scoped[index].IsInternal = registeredDomain(linkHost(scoped[index])) == domain
	}
	snapshot.Links = scoped
	return snapshot
}

func companyDomain(snapshot model.Snapshot) string {
	if snapshot.Site.FinalDomain != "" {
		return registeredDomain(snapshot.Site.FinalDomain)
	}
	if snapshot.Site.FinalURL != "" {
		return registeredDomain(hostOf(snapshot.Site.FinalURL))
	}
	return registeredDomain(hostOf(snapshot.Site.Website))
}

func companyLabel(domain string) string {
	label, _, _ := strings.Cut(domain, ".")
	return label
}

func subdomainLabel(host string, domain string) string {
	host = strings.TrimPrefix(host, "www.")
	if domain == "" || !strings.HasSuffix(host, "."+domain) {
		return ""
	}
	rest := strings.TrimSuffix(host, "."+domain)
	if index := strings.LastIndex(rest, "."); index >= 0 {
		return rest[index+1:]
	}
	return rest
}
