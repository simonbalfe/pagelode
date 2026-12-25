package discovery

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

type scriptFetcher struct {
	mu        sync.Mutex
	bodies    map[string]string
	requested []string
}

func (f *scriptFetcher) Fetch(_ context.Context, target string, _ fetch.Session) (fetch.Document, error) {
	f.mu.Lock()
	f.requested = append(f.requested, target)
	f.mu.Unlock()
	body, ok := f.bodies[target]
	if !ok {
		return fetch.Document{}, errors.New("not found")
	}
	return fetch.Document{StatusCode: 200, FinalURL: target, Type: fetch.ContentText, Text: body}, nil
}

func scriptPageCapture() fetch.Document {
	return fetch.Document{
		Provider:   fetch.ProviderPatchright,
		StatusCode: 200,
		FinalURL:   "https://app.acme.io/shop",
		Type:       fetch.ContentHTML,
		HTML:       `<html><head><title>Shop</title></head><body><p>` + strings.Repeat("Products and prices. ", 40) + `</p><script src="/main.js"></script><script src="https://cdn.other.net/x.js"></script><script>fetch("/api/inline-config")</script></body></html>`,
		Traffic: &fetch.Capture{Entries: []fetch.Exchange{
			{URL: "https://app.acme.io/shop", Method: "GET", ResourceType: "document", Status: 200, MIMEType: "text/html"},
			{URL: "https://static.acme.io/app.js", Method: "GET", ResourceType: "script", Status: 200, MIMEType: "application/javascript"},
			{URL: "https://app.acme.io/_next/static/chunks/framework-1a2b.js", Method: "GET", ResourceType: "script", Status: 200},
			{URL: "https://app.acme.io/api/products?page=1", Method: "GET", ResourceType: "fetch", Status: 200, MIMEType: "application/json", ResponseBody: `{"items":[]}`},
		}},
	}
}

func newScriptFetcher() *scriptFetcher {
	return &scriptFetcher{bodies: map[string]string{
		"https://static.acme.io/app.js": `fetch("/api/products?page=2"); axios.post("/api/cart/" + id, item); new WebSocket("wss://rt.acme.io/live"); const r = "/pricing"; fetch("https://www.google-analytics.com/collect"); const u = "/api/cart/" + other;`,
		"https://app.acme.io/main.js":   `$.ajax({url: "/api/orders/7", type: "DELETE"}); var gql = "/graphql";`,
	}}
}

func TestDiscoverScriptsReportsUncalledEndpoints(t *testing.T) {
	fetcher := newScriptFetcher()
	service := New(&captureStub{document: scriptPageCapture()}).WithScripts(fetcher)
	report, err := service.Discover(context.Background(), Request{URL: "https://app.acme.io/shop", Scripts: true})
	if err != nil {
		t.Fatal(err)
	}
	type found struct{ url, method, protocol, kind, source string }
	var got []found
	for _, endpoint := range report.ScriptEndpoints {
		if endpoint.Status != "unverified" || endpoint.Snippet != "" {
			t.Errorf("endpoint %+v must be unverified without a snippet", endpoint)
		}
		got = append(got, found{endpoint.URL, endpoint.Method, endpoint.Protocol, endpoint.Kind, endpoint.Source})
	}
	want := []found{
		{"https://app.acme.io/api/cart/{param}", "POST", "rest", "call", "https://static.acme.io/app.js"},
		{"wss://rt.acme.io/live", "GET", "websocket", "call", "https://static.acme.io/app.js"},
		{"https://app.acme.io/api/orders/7", "DELETE", "rest", "call", "https://app.acme.io/main.js"},
		{"https://app.acme.io/graphql", "", "graphql", "string", "https://app.acme.io/main.js"},
		{"https://app.acme.io/api/inline-config", "GET", "rest", "call", "inline"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("scriptEndpoints =\n%+v\nwant\n%+v", got, want)
	}
	if report.ScriptEndpoints[2].Path != "/api/orders/{id}" || report.ScriptEndpoints[0].Host != "app.acme.io" {
		t.Errorf("paths = %+v", report.ScriptEndpoints)
	}
	slices.Sort(fetcher.requested)
	if !slices.Equal(fetcher.requested, []string{"https://app.acme.io/main.js", "https://static.acme.io/app.js"}) {
		t.Errorf("fetched %v; libraries and third-party scripts must not be fetched", fetcher.requested)
	}
	if report.Summary.ScriptsScanned != 3 || report.Summary.ScriptEndpoints != len(want) || len(report.Endpoints) != 1 {
		t.Errorf("summary = %+v, endpoints = %d", report.Summary, len(report.Endpoints))
	}
	if !slices.ContainsFunc(report.Warnings, func(warning string) bool { return strings.Contains(warning, "unverified") }) {
		t.Errorf("warnings %v must mark script endpoints unverified", report.Warnings)
	}
}

func TestDiscoverScriptsVerboseKeepsSnippets(t *testing.T) {
	service := New(&captureStub{document: scriptPageCapture()}).WithScripts(newScriptFetcher())
	report, err := service.Discover(context.Background(), Request{URL: "https://app.acme.io/shop", Scripts: true, Verbose: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.ScriptEndpoints) == 0 || !strings.HasPrefix(report.ScriptEndpoints[0].Snippet, "axios.post(") {
		t.Fatalf("scriptEndpoints = %+v", report.ScriptEndpoints)
	}
}

func TestDiscoverWithoutScriptsDoesNotFetch(t *testing.T) {
	fetcher := newScriptFetcher()
	report, err := New(&captureStub{document: scriptPageCapture()}).WithScripts(fetcher).Discover(context.Background(), Request{URL: "https://app.acme.io/shop"})
	if err != nil {
		t.Fatal(err)
	}
	if report.ScriptEndpoints != nil || len(fetcher.requested) != 0 || report.Summary.ScriptsScanned != 0 {
		t.Fatalf("scriptEndpoints = %+v, fetched %v", report.ScriptEndpoints, fetcher.requested)
	}
}

func TestDiscoverScriptsWithoutFetcherScansCapturedBodies(t *testing.T) {
	document := scriptPageCapture()
	document.Traffic.Entries[1].ResponseBody = `fetch("/api/captured", {method: "PUT"})`
	report, err := New(&captureStub{document: document}).Discover(context.Background(), Request{URL: "https://app.acme.io/shop", Scripts: true})
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, endpoint := range report.ScriptEndpoints {
		urls = append(urls, endpoint.Method+" "+endpoint.URL)
	}
	if !slices.Equal(urls, []string{"PUT https://app.acme.io/api/captured", "GET https://app.acme.io/api/inline-config"}) {
		t.Fatalf("scriptEndpoints = %v", urls)
	}
	if !slices.ContainsFunc(report.Warnings, func(warning string) bool { return strings.Contains(warning, "script fetching unavailable") }) {
		t.Errorf("warnings = %v", report.Warnings)
	}
}

func TestHARDiscoveryScansScriptBodies(t *testing.T) {
	var page, script, api HAREntry
	page.Request.URL = "https://app.acme.io/"
	page.Request.Method = "GET"
	page.Response.Status = 200
	page.Response.Content.MIMEType = "text/html"
	page.Response.Content.Text = `<html><body><script>fetch("/api/session", {method: "POST"})</script></body></html>`
	page.ResourceType = "document"
	script.Request.URL = "https://app.acme.io/static/main.4f2a.js"
	script.Request.Method = "GET"
	script.Response.Status = 200
	script.Response.Content.MIMEType = "application/javascript"
	script.Response.Content.Encoding = "base64"
	script.Response.Content.Text = base64.StdEncoding.EncodeToString([]byte(`xhr.open("PATCH", "/api/profile/" + id); fetch("/api/feed")`))
	script.ResourceType = "script"
	api.Request.URL = "https://app.acme.io/api/feed"
	api.Request.Method = "GET"
	api.Response.Status = 200
	api.Response.Content.MIMEType = "application/json"
	api.Response.Content.Text = `{"items":[{"id":1}]}`
	har := HAR{Log: HARLog{Entries: []HAREntry{page, script, api}}}
	report, err := New(nil).Discover(context.Background(), Request{HAR: &har, Scripts: true})
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, endpoint := range report.ScriptEndpoints {
		urls = append(urls, endpoint.Method+" "+endpoint.URL+" "+endpoint.Source)
	}
	want := []string{"PATCH https://app.acme.io/api/profile/{param} https://app.acme.io/static/main.4f2a.js", "POST https://app.acme.io/api/session inline"}
	if !slices.Equal(urls, want) {
		t.Fatalf("scriptEndpoints = %v, want %v", urls, want)
	}
}
