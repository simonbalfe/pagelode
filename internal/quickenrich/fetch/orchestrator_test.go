package fetch

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type stubFetcher struct {
	document Document
	err      error
	calls    int
}

func (s *stubFetcher) Fetch(context.Context, string, Session) (Document, error) {
	s.calls++
	return s.document, s.err
}

func TestHTTPResultsNeedingABrowserUseTheBrowserService(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		html string
	}{
		{name: "blocked", html: `<html><title>Just a moment</title><body><form id="challenge-form" action="?__cf_chl_f_tk=x"></form></body></html>`},
		{name: "javascript shell", html: `<html><body><div id="root"></div><script src="/1.js"></script><script src="/2.js"></script><script src="/3.js"></script><script src="/4.js"></script></body></html>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			httpFetcher := &stubFetcher{document: Document{Provider: ProviderTLS, StatusCode: 200, FinalURL: "https://example.com", Type: ContentHTML, HTML: test.html}}
			browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}
			routes := NewRoutes(time.Hour, nil)
			service := NewService(httpFetcher, nil, browserFetcher, nil, routes, NewClearances(time.Hour))

			handoff, err := service.ExtractHTTP(context.Background(), "https://example.com")
			if err != nil {
				t.Fatalf("ExtractHTTP() error = %v", err)
			}
			if handoff.Outcome != OutcomeNeedsBrowser || browserFetcher.calls != 0 {
				t.Fatalf("ExtractHTTP() outcome = %q with %d browser calls, want %q and none", handoff.Outcome, browserFetcher.calls, OutcomeNeedsBrowser)
			}
			result, err := service.ExtractBrowser(context.Background(), "https://example.com")
			if err != nil {
				t.Fatalf("ExtractBrowser() error = %v", err)
			}
			if result.Provider != ProviderPatchright || browserFetcher.calls != 1 {
				t.Errorf("ExtractBrowser() provider = %q with %d browser calls, want patchright once", result.Provider, browserFetcher.calls)
			}
			if got, ok := routes.Preferred("example.com"); !ok || got != ProviderPatchright {
				t.Errorf("route after browser success = %q, %v; want patchright remembered", got, ok)
			}
		})
	}
}

func TestBlockedBrowserEscalatesToCapSolver(t *testing.T) {
	t.Parallel()

	httpFetcher := &stubFetcher{document: usableDocument(ProviderTLS)}
	browserFetcher := &stubFetcher{document: Document{
		Provider: ProviderPatchright, StatusCode: 403, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><title>Just a moment</title><body><form id="challenge-form"></form></body></html>`,
	}}
	capSolverFetcher := &stubFetcher{document: usableDocument(ProviderCapSolver)}
	service := testService(httpFetcher, browserFetcher, capSolverFetcher, []string{"example.com"})

	result, err := service.ExtractBrowser(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("ExtractBrowser() error = %v", err)
	}
	if result.Provider != ProviderCapSolver {
		t.Errorf("provider = %q, want capsolver", result.Provider)
	}
	if httpFetcher.calls != 0 {
		t.Errorf("HTTP calls = %d, want 0", httpFetcher.calls)
	}
	if browserFetcher.calls != 1 || capSolverFetcher.calls != 1 {
		t.Errorf("calls = browser:%d capsolver:%d, want 1 each", browserFetcher.calls, capSolverFetcher.calls)
	}
}

func TestExtractHTTPHandsBrowserWorkToTheBrowserStage(t *testing.T) {
	t.Parallel()
	shell := Document{Provider: ProviderTLS, StatusCode: 200, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><div id="root"></div><script src="/1.js"></script><script src="/2.js"></script><script src="/3.js"></script><script src="/4.js"></script></body></html>`}
	for _, test := range []struct {
		name        string
		http        Document
		protected   []string
		wantOutcome string
		wantHTTP    int
	}{
		{name: "usable over HTTP", http: usableDocument(ProviderTLS), wantOutcome: "ok", wantHTTP: 1},
		{name: "javascript shell", http: shell, wantOutcome: OutcomeNeedsBrowser, wantHTTP: 1},
		{name: "client-rendered app stays in the HTTP stage", http: clientAppDocument(ProviderTLS, 10), wantOutcome: "ok", wantHTTP: 1},
		{name: "dead page", http: Document{Provider: ProviderTLS, StatusCode: 404, FinalURL: "https://example.com", Type: ContentHTML}, wantOutcome: "dead", wantHTTP: 1},
		{name: "non-HTML response the browser cannot extract", http: Document{Provider: ProviderTLS, StatusCode: 200, FinalURL: "https://example.com/report.pdf", Type: ContentPDF}, wantOutcome: "failed", wantHTTP: 1},
		{name: "browser route remembered", http: usableDocument(ProviderTLS), protected: []string{"example.com"}, wantOutcome: OutcomeNeedsBrowser, wantHTTP: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			httpFetcher := &stubFetcher{document: test.http}
			browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}
			capSolverFetcher := &stubFetcher{document: usableDocument(ProviderCapSolver)}
			service := testService(httpFetcher, browserFetcher, capSolverFetcher, test.protected)

			result, err := service.ExtractHTTP(context.Background(), "https://example.com")
			if err != nil {
				t.Fatalf("ExtractHTTP() error = %v", err)
			}
			if result.Outcome != test.wantOutcome {
				t.Errorf("ExtractHTTP() outcome = %q, want %q", result.Outcome, test.wantOutcome)
			}
			if httpFetcher.calls != test.wantHTTP || browserFetcher.calls != 0 || capSolverFetcher.calls != 0 {
				t.Errorf("calls = http:%d browser:%d capsolver:%d, want http:%d and no browser or CapSolver", httpFetcher.calls, browserFetcher.calls, capSolverFetcher.calls, test.wantHTTP)
			}
		})
	}
}

func TestExtractBrowserReturnsCapacityErrorsInsteadOfFailing(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		err  error
	}{
		{name: "saturated", err: fmt.Errorf("patchright: saturated: %w", ErrSaturated)},
		{name: "unreachable", err: fmt.Errorf("patchright: connection refused: %w", ErrUnavailable)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			browserFetcher := &stubFetcher{err: test.err}
			capSolverFetcher := &stubFetcher{document: usableDocument(ProviderCapSolver)}
			routes := NewRoutes(time.Hour, nil)
			service := NewService(&stubFetcher{}, nil, browserFetcher, capSolverFetcher, routes, NewClearances(time.Hour))

			_, err := service.ExtractBrowser(context.Background(), "https://example.com")
			if !errors.Is(err, test.err) {
				t.Fatalf("ExtractBrowser() error = %v, want it to wrap %v", err, test.err)
			}
			if capSolverFetcher.calls != 0 {
				t.Errorf("CapSolver calls = %d, want 0 while the browser has no capacity", capSolverFetcher.calls)
			}
			if _, ok := routes.Preferred("example.com"); ok {
				t.Error("route remembered after a capacity error, want none")
			}
		})
	}
}

func TestRejectedCertificateEndsInTheHTTPStage(t *testing.T) {
	t.Parallel()
	chrome := &stubFetcher{}
	service := testService(&stubFetcher{err: fmt.Errorf("http fetch: request: %w", x509.UnknownAuthorityError{})}, chrome, nil, nil)

	result, err := service.ExtractHTTP(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("ExtractHTTP() error = %v", err)
	}
	if result.Outcome != "failed" || result.Provider != ProviderTLS || chrome.calls != 0 {
		t.Errorf("outcome %q provider %q with %d browser calls, want failed from tls with none", result.Outcome, result.Provider, chrome.calls)
	}
}

func TestNetworkErrorHandsOffToTheBrowserWhichNamesTheLastEngine(t *testing.T) {
	t.Parallel()
	chrome := &stubFetcher{err: errors.New("patchright: render_failed: net::ERR_NAME_NOT_RESOLVED")}
	service := testService(&stubFetcher{err: errors.New("http fetch: request: dial tcp: lookup example.com: no such host")}, chrome, nil, nil)

	handoff, err := service.ExtractHTTP(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("ExtractHTTP() error = %v", err)
	}
	if handoff.Outcome != OutcomeNeedsBrowser || chrome.calls != 0 {
		t.Fatalf("ExtractHTTP() outcome %q with %d browser calls, want %q and none", handoff.Outcome, chrome.calls, OutcomeNeedsBrowser)
	}
	result, err := service.ExtractBrowser(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("ExtractBrowser() error = %v", err)
	}
	if result.Outcome != "failed" || result.Provider != ProviderPatchright || chrome.calls != 1 {
		t.Errorf("outcome %q provider %q with %d browser calls, want failed from patchright after one", result.Outcome, result.Provider, chrome.calls)
	}
}

type vendorSolver struct {
	stubFetcher
	vendors []string
}

func (v *vendorSolver) Solves(vendor string) bool {
	for _, supported := range v.vendors {
		if supported == vendor {
			return true
		}
	}
	return false
}

func TestAntiBotVendorDecidesWhenCapSolverRuns(t *testing.T) {
	t.Parallel()
	dataDome := Document{Provider: ProviderLightpanda, StatusCode: 403, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><script>var dd={'rt':'c','t':'fe'}</script><script src="https://ct.captcha-delivery.com/c.js"></script></body></html>`}
	imperva := Document{Provider: ProviderLightpanda, StatusCode: 200, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><iframe src="/_Incapsula_Resource?SWUDNSAI=31&incident_id=1"></iframe></body></html>`}
	for _, test := range []struct {
		name          string
		lightpanda    Document
		solver        Document
		wantProvider  Provider
		wantChrome    int
		wantCapSolver int
	}{
		{name: "DataDome is solved before Chrome", lightpanda: dataDome, solver: usableDocument(ProviderCapSolver), wantProvider: ProviderCapSolver, wantChrome: 0, wantCapSolver: 1},
		{name: "a failed DataDome solve still tries Chrome", lightpanda: dataDome, solver: dataDome, wantProvider: ProviderPatchright, wantChrome: 1, wantCapSolver: 1},
		{name: "Imperva never reaches CapSolver", lightpanda: imperva, solver: usableDocument(ProviderCapSolver), wantProvider: ProviderPatchright, wantChrome: 1, wantCapSolver: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			chrome := &stubFetcher{document: usableDocument(ProviderPatchright)}
			solver := &vendorSolver{stubFetcher: stubFetcher{document: test.solver}, vendors: []string{VendorCloudflare, VendorDataDome}}
			service := NewService(&stubFetcher{}, &stubFetcher{document: test.lightpanda}, chrome, solver, NewRoutes(time.Hour, nil), NewClearances(time.Hour))

			result, err := service.ExtractBrowser(context.Background(), "https://example.com")
			if err != nil {
				t.Fatalf("ExtractBrowser() error = %v", err)
			}
			if result.Provider != test.wantProvider || chrome.calls != test.wantChrome || solver.calls != test.wantCapSolver {
				t.Errorf("provider %q with chrome:%d capsolver:%d calls, want %q with chrome:%d capsolver:%d", result.Provider, chrome.calls, solver.calls, test.wantProvider, test.wantChrome, test.wantCapSolver)
			}
			if got := result.Attempts[0].AntiBot; got == "" {
				t.Errorf("first attempt antiBot is empty, want the vendor")
			}
		})
	}
}

func testService(httpFetcher Fetcher, browserFetcher Fetcher, capSolverFetcher Fetcher, protected []string) *Service {
	return NewService(httpFetcher, nil, browserFetcher, capSolverFetcher, NewRoutes(time.Hour, protected), NewClearances(time.Hour))
}

func TestLightpandaRendersBeforeChrome(t *testing.T) {
	t.Parallel()
	shell := Document{Provider: ProviderLightpanda, StatusCode: 200, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><div id="root"></div><script src="/1.js"></script><script src="/2.js"></script><script src="/3.js"></script><script src="/4.js"></script></body></html>`}
	blocked := Document{Provider: ProviderLightpanda, StatusCode: 403, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><title>Just a moment</title><body><form id="challenge-form" action="?__cf_chl_f_tk=x"></form></body></html>`}
	for _, test := range []struct {
		name           string
		protected      []string
		lightpanda     *stubFetcher
		wantProvider   Provider
		wantLightpanda int
		wantChrome     int
		wantRoute      bool
	}{
		{name: "rendered page skips Chrome", lightpanda: &stubFetcher{document: usableDocument(ProviderLightpanda)}, wantProvider: ProviderLightpanda, wantLightpanda: 1, wantChrome: 0},
		{name: "client app takes Lightpanda content", lightpanda: &stubFetcher{document: clientAppDocument(ProviderLightpanda, 40)}, wantProvider: ProviderLightpanda, wantLightpanda: 1, wantChrome: 0},
		{name: "shell Lightpanda cannot render goes to Chrome", lightpanda: &stubFetcher{document: shell}, wantProvider: ProviderPatchright, wantLightpanda: 1, wantChrome: 1, wantRoute: true},
		{name: "blocked Lightpanda page goes to Chrome", lightpanda: &stubFetcher{document: blocked}, wantProvider: ProviderPatchright, wantLightpanda: 1, wantChrome: 1, wantRoute: true},
		{name: "Lightpanda failure goes to Chrome", lightpanda: &stubFetcher{err: errors.New("lightpanda: CouldntResolveHost")}, wantProvider: ProviderPatchright, wantLightpanda: 1, wantChrome: 1, wantRoute: true},
		{name: "protected domain skips Lightpanda", protected: []string{"example.com"}, lightpanda: &stubFetcher{document: usableDocument(ProviderLightpanda)}, wantProvider: ProviderPatchright, wantLightpanda: 0, wantChrome: 1, wantRoute: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			chrome := &stubFetcher{document: clientAppDocument(ProviderPatchright, 40)}
			routes := NewRoutes(time.Hour, test.protected)
			service := NewService(&stubFetcher{}, test.lightpanda, chrome, nil, routes, NewClearances(time.Hour))

			result, err := service.ExtractBrowser(context.Background(), "https://example.com")
			if err != nil {
				t.Fatalf("ExtractBrowser() error = %v", err)
			}
			if result.Provider != test.wantProvider || test.lightpanda.calls != test.wantLightpanda || chrome.calls != test.wantChrome {
				t.Errorf("provider %q with lightpanda:%d chrome:%d calls, want %q with lightpanda:%d chrome:%d", result.Provider, test.lightpanda.calls, chrome.calls, test.wantProvider, test.wantLightpanda, test.wantChrome)
			}
			if got, ok := routes.Preferred("example.com"); ok != test.wantRoute {
				t.Errorf("patchright route remembered = %v (%q), want %v", ok, got, test.wantRoute)
			}
		})
	}
}

func usableDocument(provider Provider) Document {
	return Document{
		Provider:   provider,
		StatusCode: 200,
		FinalURL:   "https://example.com/",
		Title:      "Example",
		Type:       ContentHTML,
		HTML:       `<html><head><title>Example</title></head><body><main><h1>Example</h1><p>This page contains enough readable content for the extraction pipeline to accept it successfully without another browser escalation.</p></main></body></html>`,
	}
}

func TestBoundedLimitsContentUnlessLimitIsZero(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("a", DefaultMaxCharacters*2)
	for _, test := range []struct {
		name  string
		limit int
		want  string
	}{
		{name: "default", limit: DefaultMaxCharacters, want: strings.Repeat("a", DefaultMaxCharacters) + "\n\n[truncated]"},
		{name: "custom", limit: 10, want: strings.Repeat("a", 10) + "\n\n[truncated]"},
		{name: "unlimited", limit: 0, want: text},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := bounded(text, test.limit); got != test.want {
				t.Fatalf("content length = %d, want %d", len(got), len(test.want))
			}
		})
	}
}

func thinDocument(scripts int) Document {
	return Document{
		Provider:   ProviderTLS,
		StatusCode: 200,
		FinalURL:   "https://example.com/",
		Type:       ContentHTML,
		HTML:       `<html><head><title>Story</title></head><body><p>Short intro before the application takes over.</p>` + strings.Repeat(`<script src="/bundle.js"></script>`, scripts) + `</body></html>`,
	}
}

func TestThinScriptPageHandsOffToTheBrowser(t *testing.T) {
	t.Parallel()
	browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}

	result, err := testService(&stubFetcher{document: thinDocument(3)}, browserFetcher, nil, nil).ExtractHTTP(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("ExtractHTTP() error = %v", err)
	}
	if result.Outcome != OutcomeNeedsBrowser || browserFetcher.calls != 0 {
		t.Fatalf("outcome = %q with %d browser calls; want %q and none", result.Outcome, browserFetcher.calls, OutcomeNeedsBrowser)
	}
	if got := result.Attempts[0].Outcome; got != "thin" {
		t.Errorf("first attempt outcome = %q, want thin", got)
	}
	if result.Plain == nil || !strings.Contains(result.Plain.HTML, "Short intro") {
		t.Errorf("plain document = %+v, want the HTTP page kept for the caller", result.Plain)
	}
}

func TestShortPageWithoutScriptsStaysOnHTTP(t *testing.T) {
	t.Parallel()
	browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}

	result, err := testService(&stubFetcher{document: thinDocument(0)}, browserFetcher, nil, nil).ExtractHTTP(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("ExtractHTTP() error = %v", err)
	}
	if result.Outcome != "ok" || result.Provider != ProviderTLS || browserFetcher.calls != 0 {
		t.Fatalf("outcome = %q provider = %q browser calls = %d; want ok from tls and no browser call", result.Outcome, result.Provider, browserFetcher.calls)
	}
}

func clientAppDocument(provider Provider, paragraphs int) Document {
	return Document{
		Provider:   provider,
		StatusCode: 200,
		FinalURL:   "https://example.com/",
		Title:      "Repository",
		Type:       ContentHTML,
		HTML:       `<html><head><title>Repository</title></head><body><react-app><main><h1>Repository</h1>` + strings.Repeat(`<p>A file listing row with a name, a commit message, and a date.</p>`, paragraphs) + `</main></react-app></body></html>`,
	}
}

func TestNewRunStateRejectsInvalidOptions(t *testing.T) {
	t.Parallel()
	for name, options := range map[string]Options{
		"unknown mode":     {Mode: "everything"},
		"negative maximum": {MaxCharacters: -1},
	} {
		if _, err := newRunState("https://example.com", options); err == nil {
			t.Errorf("newRunState() accepted %s", name)
		}
	}
}

type sequenceFetcher struct {
	documents []Document
	calls     int
}

func (s *sequenceFetcher) Fetch(context.Context, string, Session) (Document, error) {
	document := s.documents[min(s.calls, len(s.documents)-1)]
	s.calls++
	return document, nil
}

type recordingProxy struct {
	hosts []string
}

func (r *recordingProxy) Escalate(host string) bool {
	for _, known := range r.hosts {
		if known == host {
			return false
		}
	}
	r.hosts = append(r.hosts, host)
	return true
}

func challengeDocument(provider Provider) Document {
	return Document{Provider: provider, StatusCode: 403, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><title>Just a moment</title><body><form id="challenge-form" action="?__cf_chl_f_tk=x"></form></body></html>`}
}

func TestProxyIsOnlyAFallbackAfterABlock(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name        string
		http        []Document
		proxy       bool
		wantOutcome string
		wantCalls   int
		wantProxied int
	}{
		{name: "open site never uses the proxy", http: []Document{usableDocument(ProviderTLS)}, proxy: true, wantOutcome: "ok", wantCalls: 1, wantProxied: 0},
		{name: "blocked site retries once through the proxy", http: []Document{challengeDocument(ProviderTLS), usableDocument(ProviderTLS)}, proxy: true, wantOutcome: "ok", wantCalls: 2, wantProxied: 1},
		{name: "blocked through the proxy too goes to the browser", http: []Document{challengeDocument(ProviderTLS)}, proxy: true, wantOutcome: OutcomeNeedsBrowser, wantCalls: 2, wantProxied: 1},
		{name: "no proxy configured goes to the browser", http: []Document{challengeDocument(ProviderTLS)}, proxy: false, wantOutcome: OutcomeNeedsBrowser, wantCalls: 1, wantProxied: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			httpFetcher := &sequenceFetcher{documents: test.http}
			service := testService(httpFetcher, &stubFetcher{document: usableDocument(ProviderPatchright)}, nil, nil)
			proxy := &recordingProxy{}
			if test.proxy {
				service.WithProxyFallback(proxy)
			}
			result, err := service.ExtractHTTP(context.Background(), "https://example.com")
			if err != nil {
				t.Fatalf("ExtractHTTP() error = %v", err)
			}
			if result.Outcome != test.wantOutcome || httpFetcher.calls != test.wantCalls || len(proxy.hosts) != test.wantProxied {
				t.Errorf("outcome %q after %d fetches with %d proxied hosts, want %q after %d with %d", result.Outcome, httpFetcher.calls, len(proxy.hosts), test.wantOutcome, test.wantCalls, test.wantProxied)
			}
		})
	}
}

func TestBlockedBrowserRenderRetriesThroughTheProxy(t *testing.T) {
	t.Parallel()
	chrome := &sequenceFetcher{documents: []Document{challengeDocument(ProviderPatchright), usableDocument(ProviderPatchright)}}
	proxy := &recordingProxy{}
	service := testService(&stubFetcher{}, chrome, nil, nil).WithProxyFallback(proxy)
	result, err := service.ExtractBrowser(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("ExtractBrowser() error = %v", err)
	}
	if result.Outcome != "ok" || chrome.calls != 2 || len(proxy.hosts) != 1 {
		t.Errorf("outcome %q after %d renders with %d proxied hosts, want ok after 2 with 1", result.Outcome, chrome.calls, len(proxy.hosts))
	}
}
