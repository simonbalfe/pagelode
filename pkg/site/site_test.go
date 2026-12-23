package site

import (
	"strings"
	"testing"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

func TestRedirectType(t *testing.T) {
	cases := []struct {
		host, final string
		want        RedirectType
	}{
		{"example.com", "https://example.com/", RedirectNone},
		{"example.com", "http://example.com/", RedirectSameSite},
		{"example.com", "https://www.example.com/", RedirectSameSite},
		{"example.com", "https://example.com/en/", RedirectSameDomainPath},
		{"example.com", "https://shop.example.com/", RedirectSameDomainPath},
		{"example.com", "https://other.org/", RedirectOtherDomain},
	}
	for _, tc := range cases {
		if got := redirectType(tc.host, tc.final); got != tc.want {
			t.Errorf("redirectType(%s, %s) = %s, want %s", tc.host, tc.final, got, tc.want)
		}
	}
}

func TestParkingHost(t *testing.T) {
	cases := map[string]string{
		"https://www.expireddomains.com/domain/acmewidgets.com":    "expireddomains",
		"https://sedo.com/search/details/?domain=acmewidgets.com":  "sedo",
		"https://www.hugedomains.com/domain_profile.cfm?d=x.com":   "hugedomains",
		"https://forsale.godaddy.com/forsale/x.com":                "godaddy",
		"https://www.godaddy.com/domainsearch/find?domain=x.com":   "godaddy",
		"https://www.buydomains.com/lander/acmewidgets.com":        "buydomains",
		"https://www.squadhelp.com/name/acmewidgets.com":           "squadhelp",
		"https://www.domainmarket.com/buynow/acmewidgets.com":      "domainmarket",
		"https://www.brandbucket.com/names/acmewidgets":            "brandbucket",
		"https://www.godaddy.com/hosting":                          "",
		"https://notsedo.com/":                                     "",
		"https://example.com/":                                     "",
	}
	for raw, want := range cases {
		got, ok := parkingHost(raw)
		if got != want || ok != (want != "") {
			t.Errorf("parkingHost(%s) = %q, %v, want %q", raw, got, ok, want)
		}
	}
}

func TestLinkInBioHost(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://linktr.ee/acmewidgets", true},
		{"https://www.linktr.ee/acmewidgets", true},
		{"https://beacons.ai/acmewidgets", true},
		{"https://acmewidgets.bio.link/", true},
		{"https://hoo.be/acmewidgets", true},
		{"https://acmewidgets.com/", false},
		{"https://linktree-acme.com/", false},
		{"https://shop.acmewidgets.com/linktr.ee", false},
	}
	for _, tc := range cases {
		if got := linkInBioHost(tc.url); got != tc.want {
			t.Errorf("linkInBioHost(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestRelatedRedirect(t *testing.T) {
	related, _ := relatedRedirect("acmewidgets.com", "https://acme.com/", parse(`<title>Home</title>`))
	if !related {
		t.Error("final domain contained in input domain should be related")
	}
	related, _ = relatedRedirect("acmewidgets.com", "https://parent.com/", parse(`<title>Parent - formerly Acme Widgets</title>`))
	if !related {
		t.Error("title mention should be related")
	}
	related, _ = relatedRedirect("acmewidgets.com", "https://parent.com/", parse(`<a href="https://www.acmewidgets.com/legacy">old</a>`))
	if !related {
		t.Error("link back should be related")
	}
	related, _ = relatedRedirect("super-comments.com", "https://youscale.it/", parse(`<title>YouScale</title><h1>Scale</h1>`))
	if related {
		t.Error("unrelated destination reported as related")
	}
}

func TestPlaceholderState(t *testing.T) {
	cases := map[string]string{
		`<title>Welcome to nginx!</title><body>If you see this page, the nginx web server is successfully installed.</body>`: "default_page",
		`<title>Coming Soon</title><body>Our site is launching</body>`:                                                       "coming_soon",
		`<title>Index of /</title><body><pre><a href="../">Parent Directory</a></pre></body>`:                                "directory_listing",
		`<title>Acme</title><body>We make widgets for everyone.</body>`:                                                      "",
	}
	for raw, want := range cases {
		if got, _ := placeholderState(parse(raw)); got != want {
			t.Errorf("placeholderState(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestChallenge(t *testing.T) {
	doc1 := fetch.Document{StatusCode: 403, Type: fetch.ContentHTML, HTML: `<title>Attention Required! | Cloudflare</title><body>Sorry, you have been blocked</body>`}
	blocked := challenge(doc1, parse(doc1.HTML))
	if !blocked.found || blocked.vendor != "cloudflare" {
		t.Errorf("cloudflare block = %+v", blocked)
	}
	doc2 := fetch.Document{StatusCode: 200, Type: fetch.ContentHTML, HTML: `<title>Just a moment...</title>`}
	interstitial := challenge(doc2, parse(doc2.HTML))
	if !interstitial.found || interstitial.vendor != "cloudflare" {
		t.Errorf("cloudflare interstitial = %+v", interstitial)
	}
	doc3 := fetch.Document{StatusCode: 200, Type: fetch.ContentHTML, HTML: `<title>Acme</title><body><p>` + strings.Repeat("Widgets for every workshop. ", 80) + `</p><form><div class="g-recaptcha"></div></form><a href="/a">a</a><a href="/b">b</a><a href="/c">c</a><a href="/d">d</a><a href="/e">e</a></body>`}
	page := challenge(doc3, parse(doc3.HTML))
	if page.found {
		t.Errorf("contact form captcha reported as challenge: %+v", page)
	}
}

func TestEnglishCandidates(t *testing.T) {
	home := parse(`<html lang="de"><head><link rel="alternate" hreflang="de" href="/de/"><link rel="alternate" hreflang="en-gb" href="/en-gb/"><link rel="alternate" hreflang="x-default" href="/"></head></html>`)
	got := englishCandidates(home, "https://example.de/de/")
	want := []string{"https://example.de/en-gb/", "https://example.de/", "https://example.de/en/"}
	if len(got) != len(want) {
		t.Fatalf("englishCandidates = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("englishCandidates[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestNormalizeInput(t *testing.T) {
	cases := []struct{ input, host, start string }{
		{"Example.com", "example.com", ""},
		{"https://www.example.com/", "www.example.com", ""},
		{"https://example.com/about", "example.com", "https://example.com/about"},
		{"example.com/about", "example.com", "https://example.com/about"},
	}
	for _, tc := range cases {
		host, start, err := normalizeInput(tc.input)
		if err != nil || host != tc.host || start != tc.start {
			t.Errorf("normalizeInput(%s) = %s, %s, %v", tc.input, host, start, err)
		}
	}
	if _, _, err := normalizeInput("ftp://example.com"); err == nil {
		t.Error("ftp URL accepted")
	}
}
