package links

import (
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

func Normalize(raw, base string) (string, bool) {
	raw = strings.TrimSpace(raw)
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") {
		return lower, true
	}
	ref, ok := resolveURL(raw, base)
	if !ok {
		return "", false
	}
	ref.Scheme = strings.ToLower(ref.Scheme)
	if (ref.Scheme != "http" && ref.Scheme != "https") || ref.Host == "" {
		return "", false
	}
	ref.Host = strings.ToLower(ref.Host)
	ref.Fragment = ""
	ref.RawFragment = ""
	ref.User = nil
	stripTracking(ref)
	ref.ForceQuery = false
	ref.Path = strings.TrimRight(ref.Path, "/")
	ref.RawPath = ""
	return ref.String(), true
}

func resolveURL(raw, base string) (*url.URL, bool) {
	ref, err := url.Parse(raw)
	if err != nil {
		return nil, false
	}
	if base == "" {
		return ref, true
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return nil, false
	}
	return baseURL.ResolveReference(ref), true
}

func stripTracking(ref *url.URL) {
	if ref.RawQuery == "" {
		return
	}
	query := ref.Query()
	for key := range query {
		k := strings.ToLower(key)
		if strings.HasPrefix(k, "utm_") || k == "gclid" || k == "fbclid" {
			query.Del(key)
		}
	}
	ref.RawQuery = query.Encode()
}

func RegisteredDomain(host string) string {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	host = strings.TrimPrefix(host, "www.")
	if host == "" {
		return ""
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	if rest, found := strings.CutSuffix(host, "."+domain); found && hostedPlatforms[domain] {
		return rest[strings.LastIndex(rest, ".")+1:] + "." + domain
	}
	return domain
}

var hostedPlatforms = map[string]bool{
	"substack.com": true, "wordpress.com": true, "wixsite.com": true, "weebly.com": true, "squarespace.com": true,
	"webflow.io": true, "jimdofree.com": true, "godaddysites.com": true, "carrd.co": true, "notion.site": true, "google.com": true,
	"itch.io": true, "zenfolio.com": true, "ueniweb.com": true, "glossgenius.com": true,
}

func HostedPlatformSite(domain string) bool {
	_, platform, found := strings.Cut(domain, ".")
	return found && hostedPlatforms[platform]
}
