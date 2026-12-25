package fetch

import (
	"strings"
	"testing"
)

func TestDocument(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		doc  Document
		want Kind
	}{
		{
			name: "usable page",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: "<html><body><main><h1>Example</h1><p>" + strings.Repeat("Useful content. ", 20) + "</p></main></body></html>"},
			want: Accept,
		},
		{
			name: "javascript shell",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: `<html><body><div id="root"></div><script src="/1.js"></script><script src="/2.js"></script><script src="/3.js"></script><script src="/4.js"></script></body></html>`},
			want: NeedsRender,
		},
		{
			name: "javascript shell already rendered by the browser",
			doc:  Document{Provider: ProviderPatchright, StatusCode: 200, Type: ContentHTML, HTML: `<html><body><noscript>Please enable JavaScript to run this app.</noscript><div id="root"><nav>Home</nav></div><script src="/1.js"></script><script src="/2.js"></script><script src="/3.js"></script><script src="/4.js"></script></body></html>`},
			want: Accept,
		},
		{
			name: "block page rendered by the browser",
			doc:  Document{Provider: ProviderPatchright, StatusCode: 403, Type: ContentHTML, HTML: `<html><title>Just a moment...</title><body><form id="challenge-form" action="?__cf_chl_f_tk=abc"></form></body></html>`},
			want: Blocked,
		},
		{
			name: "cloudflare block",
			doc:  Document{StatusCode: 403, Type: ContentHTML, HTML: `<html><title>Just a moment...</title><body><form id="challenge-form" action="?__cf_chl_f_tk=abc"></form></body></html>`},
			want: Blocked,
		},
		{
			name: "missing resource",
			doc:  Document{StatusCode: 404, Type: ContentHTML, HTML: "<html><body>missing</body></html>"},
			want: Dead,
		},
		{
			name: "cloudflare challenge with custom title, detected by URL",
			doc:  Document{StatusCode: 200, Type: ContentHTML, FinalURL: "https://www.glassdoor.com/Reviews/index.htm?__cf_chl_rt_tk=abc", HTML: "<html><title>Security | Glassdoor</title><body><p>" + strings.Repeat("Checking things. ", 300) + "</p></body></html>"},
			want: Blocked,
		},
		{
			name: "cloudflare challenge header on a long page",
			doc:  Document{StatusCode: 200, Type: ContentHTML, Headers: map[string]string{"CF-Mitigated": "challenge"}, HTML: "<html><body><p>" + strings.Repeat("Useful content. ", 300) + "</p></body></html>"},
			want: Blocked,
		},
		{
			name: "challenge left after browser settling",
			doc:  Document{StatusCode: 200, Type: ContentHTML, Challenge: &Challenge{Vendor: ChallengeDataDome, URL: "https://geo.captcha-delivery.com/captcha/?t=fe"}, HTML: "<html><body><p>" + strings.Repeat("Useful content. ", 300) + "</p></body></html>"},
			want: Blocked,
		},
		{
			name: "Anubis proof-of-work page",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: `<html><head><title>Making sure you&#39;re not a bot!</title></head><body><main><h1>Making sure you're not a bot!</h1><p>` + strings.Repeat("Calculating. ", 40) + `</p><script id="anubis_challenge" type="application/json">{}</script></main></body></html>`},
			want: Blocked,
		},
		{
			name: "LiteSpeed reCAPTCHA bot verification",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: `<html><head><title>Bot Verification</title></head><body><form id="lsrecaptcha-form" method="POST"><h3>Verifying that you are not a robot...</h3></form></body></html>`},
			want: Blocked,
		},
		{
			name: "soft 404 served with status 200",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: "<html><title>404 Page not found | Boutique</title><body><main><p>" + strings.Repeat("Browse our other products. ", 30) + "</p></main></body></html>"},
			want: Dead,
		},
		{
			name: "soft 404 rendered by the browser",
			doc:  Document{Provider: ProviderPatchright, StatusCode: 200, Type: ContentHTML, Title: "Page not found – Gallery", HTML: "<html><body><main><p>" + strings.Repeat("Try searching instead. ", 30) + "</p></main></body></html>"},
			want: Dead,
		},
		{
			name: "parked domain for sale",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: "<html><title>example.com is for sale — Buy now for $995 | GoDaddy</title><body><main><p>" + strings.Repeat("Make an offer today. ", 30) + "</p></main></body></html>"},
			want: Dead,
		},
		{
			name: "listing page that mentions for sale is still content",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: "<html><title>Used Trucks for Sale in Weatherford, TX</title><body><main><p>" + strings.Repeat("A truck with low miles. ", 30) + "</p></main></body></html>"},
			want: Accept,
		},
		{
			name: "Imperva tracking script on a normal page",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: "<html><title>Governance</title><body><main><p>" + strings.Repeat("Board members and reports. ", 30) + `</p></main><script type="text/javascript" src="/_Incapsula_Resource?SWJIYLWA=719d34d31c8e3a6e6fffd425f7e032f3&ns=1&cb=1" async></script></body></html>`},
			want: Accept,
		},
		{
			name: "Imperva JavaScript challenge page",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: `<html> <head> <META NAME="robots" CONTENT="noindex,nofollow"> <script src="/_Incapsula_Resource?SWJIYLWA=5074a744e2e3d891814e9a2dace20bd4,719d34d31c8e3a6e6fffd425f7e032f3"> </script> <body> </body></html>`},
			want: Blocked,
		},
		{
			name: "Imperva block page",
			doc:  Document{StatusCode: 200, Type: ContentHTML, HTML: `<html><body><iframe id="main-iframe" src="/_Incapsula_Resource?SWUDNSAI=31&xinfo=1&incident_id=574000400970035119-1232750159104707126"></iframe></body></html>`},
			want: Blocked,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := Classify(test.doc); got.Kind != test.want {
				t.Errorf("Document() kind = %q, want %q; reason = %s", got.Kind, test.want, got.Reason)
			}
		})
	}
}

func TestBlockedVerdictsNameTheAntiBotVendor(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		doc  Document
		want string
	}{
		{name: "DataDome captcha", doc: Document{StatusCode: 403, Type: ContentHTML, HTML: `<html><body><script>var dd={'rt':'c'}</script><script src="https://ct.captcha-delivery.com/c.js"></script></body></html>`}, want: VendorDataDome},
		{name: "Cloudflare challenge header", doc: Document{StatusCode: 403, Type: ContentHTML, Headers: map[string]string{"CF-Mitigated": "challenge"}, HTML: "<html><body></body></html>"}, want: VendorCloudflare},
		{name: "plain 403 behind Cloudflare", doc: Document{StatusCode: 403, Type: ContentHTML, Headers: map[string]string{"cf-ray": "8f1"}, HTML: "<html><body><h1>Forbidden</h1></body></html>"}, want: VendorCloudflare},
		{name: "plain 403 with Akamai cookies", doc: Document{StatusCode: 403, Type: ContentHTML, Session: Session{Cookies: []Cookie{{Name: "_abck", Value: "x"}}}, HTML: "<html><body><h1>Forbidden</h1></body></html>"}, want: "akamai"},
		{name: "plain 403 from an unknown server", doc: Document{StatusCode: 403, Type: ContentHTML, Headers: map[string]string{"server": "nginx"}, HTML: "<html><body><h1>Forbidden</h1></body></html>"}, want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := Classify(test.doc); got.Kind != Blocked || got.Vendor != test.want {
				t.Errorf("Classify() = %q vendor %q, want blocked vendor %q", got.Kind, got.Vendor, test.want)
			}
		})
	}
}
