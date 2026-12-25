package crawl

import (
	"net/url"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

var parkingHosts = []struct {
	vendor string
	host   string
	path   string
}{
	{"sedo", "sedoparking.com", ""},
	{"parkingcrew", "parkingcrew.net", ""},
	{"bodis", "bodis.com", ""},
	{"above", "above.com", ""},
	{"dan", "dan.com", ""},
	{"afternic", "afternic.com", ""},
	{"hugedomains", "hugedomains.com", ""},
	{"godaddy", "godaddy.com", "/domainsearch"},
	{"godaddy", "forsale.godaddy.com", ""},
	{"undeveloped", "undeveloped.com", ""},
	{"expireddomains", "expireddomains.com", ""},
	{"sedo", "sedo.com", ""},
	{"buydomains", "buydomains.com", ""},
	{"domainmarket", "domainmarket.com", ""},
	{"brandbucket", "brandbucket.com", ""},
	{"squadhelp", "squadhelp.com", ""},
}

var parkingNameServers = []struct {
	vendor string
	marker string
}{
	{"sedo", "sedoparking"},
	{"bodis", "bodis"},
	{"parkingcrew", "parkingcrew"},
	{"above", "above.com"},
}

var parkingText = textmatch.MustCompile(`\b(?:this domain is for sale|buy this domain|domain may be for sale|related searches|sponsored listings)\b`)

var strongParkingText = []string{"this domain is for sale", "buy this domain", "domain may be for sale"}

func (r *run) parked(home *homeFetches) bool {
	var found finding
	parkingRedirects(&found, home.visitedURLs())
	if vendor, server, ok := parkedNameServer(r.site.NameServers); ok {
		found.add(vendor, model.Proof{URL: r.site.FinalURL, Snippet: "NS " + server, Rule: "parked.nameserver", Matched: server})
	}
	r.parkingWords(&found, home.finalPage)
	if len(found.proofs) == 0 {
		r.site.IsParkedDomain = new(false)
		r.addEvidence("is_parked_domain", model.ConfidenceHigh, model.Proof{URL: r.site.FinalURL, Snippet: "no parking host, NS or parking text", Rule: "parked.none"})
		return false
	}
	if found.vendor == "" {
		found.vendor = parkedVendorInHTML(lowerHTML(home.final.doc))
	}
	found.add("", model.Proof{URL: r.site.FinalURL, Snippet: "state=parked", Rule: "parked.state"})
	r.site.IsParkedDomain = new(true)
	r.site.ParkedVendor = found.vendor
	r.addEvidence("is_parked_domain", model.ConfidenceHigh, found.proofs...)
	return true
}

func parkingRedirects(found *finding, urls []string) {
	for _, raw := range urls {
		if vendor, ok := parkingHost(raw); ok {
			found.add(vendor, model.Proof{URL: raw, Snippet: "redirected to parking host " + hostname(raw), Rule: "parked.redirect_host", Matched: hostname(raw)})
		}
	}
}

func (r *run) parkingWords(found *finding, page parsed) {
	text := strings.ToLower(page.text) + " " + strings.ToLower(page.title)
	for rest := text; ; {
		bounds := parkingText.FindStringIndex(rest, textmatch.Fold(rest))
		if bounds == nil {
			return
		}
		match := rest[bounds[0]:bounds[1]]
		if slices.Contains(strongParkingText, match) || page.words < 1000 {
			found.add("", model.Proof{URL: r.site.FinalURL, Snippet: "text \"" + match + "\"", Rule: "parked.text", Matched: match})
		}
		rest = rest[bounds[1]:]
	}
}

func parkingHost(raw string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	path := strings.ToLower(parsed.Path)
	for _, candidate := range parkingHosts {
		if host == candidate.host || strings.HasSuffix(host, "."+candidate.host) {
			if candidate.path == "" || strings.HasPrefix(path, candidate.path) {
				return candidate.vendor, true
			}
		}
	}
	return "", false
}

func parkedNameServer(servers []string) (string, string, bool) {
	for _, server := range servers {
		lower := strings.TrimSuffix(strings.ToLower(server), ".")
		for _, candidate := range parkingNameServers {
			if strings.Contains(lower, candidate.marker) {
				return candidate.vendor, server, true
			}
		}
	}
	return "", "", false
}

func parkedVendorInHTML(body string) string {
	for _, candidate := range parkingHosts {
		if strings.Contains(body, candidate.host+candidate.path) {
			return candidate.vendor
		}
	}
	return ""
}
