package fetch

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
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
			service := NewService(httpFetcher, nil, nil, browserFetcher, nil, routes, NewClearances(time.Hour))

			result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if result.Provider != ProviderPatchright || browserFetcher.calls != 1 {
				t.Errorf("Extract() provider = %q with %d browser calls, want patchright once", result.Provider, browserFetcher.calls)
			}
			if got, ok := routes.Preferred("example.com"); !ok || got != ProviderPatchright {
				t.Errorf("route after browser success = %q, %v; want patchright remembered", got, ok)
			}
		})
	}
}

func TestProtectedDomainStartsWithTheBrowser(t *testing.T) {
	t.Parallel()

	httpFetcher := &stubFetcher{document: usableDocument(ProviderTLS)}
	browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}
	service := testService(httpFetcher, browserFetcher, nil, []string{"crunchbase.com"})

	result, err := service.Extract(context.Background(), "https://www.crunchbase.com/organization/example", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Provider != ProviderPatchright {
		t.Errorf("Extract() provider = %q, want patchright", result.Provider)
	}
	if httpFetcher.calls != 0 {
		t.Errorf("HTTP calls = %d, want zero", httpFetcher.calls)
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

	result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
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

func TestExtractEngineChoosesTheLoader(t *testing.T) {
	t.Parallel()
	shell := Document{Provider: ProviderTLS, StatusCode: 200, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><div id="root"></div><script src="/1.js"></script><script src="/2.js"></script><script src="/3.js"></script><script src="/4.js"></script></body></html>`}
	for _, test := range []struct {
		engine       Engine
		http         Document
		wantOutcome  string
		wantProvider Provider
		wantHTTP     int
		wantBrowser  int
	}{
		{engine: EngineBrowser, http: usableDocument(ProviderTLS), wantOutcome: "ok", wantProvider: ProviderPatchright, wantHTTP: 0, wantBrowser: 1},
		{engine: EngineHTTP, http: shell, wantOutcome: OutcomeNeedsBrowser, wantHTTP: 1, wantBrowser: 0},
		{engine: EngineAuto, http: shell, wantOutcome: "ok", wantProvider: ProviderPatchright, wantHTTP: 1, wantBrowser: 1},
	} {
		t.Run(string(test.engine), func(t *testing.T) {
			t.Parallel()
			httpFetcher := &stubFetcher{document: test.http}
			browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}
			options := DefaultOptions()
			options.Engine = test.engine

			result, err := testService(httpFetcher, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", options)
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if result.Outcome != test.wantOutcome || result.Provider != test.wantProvider {
				t.Errorf("Extract() = %q via %q, want %q via %q", result.Outcome, result.Provider, test.wantOutcome, test.wantProvider)
			}
			if httpFetcher.calls != test.wantHTTP || browserFetcher.calls != test.wantBrowser {
				t.Errorf("calls = http:%d browser:%d, want http:%d browser:%d", httpFetcher.calls, browserFetcher.calls, test.wantHTTP, test.wantBrowser)
			}
		})
	}
	if _, err := testService(&stubFetcher{}, nil, nil, nil).Extract(context.Background(), "https://example.com", Options{Engine: "lightpanda"}); err == nil {
		t.Error("Extract() accepted an unknown engine")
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
			service := NewService(&stubFetcher{}, nil, nil, browserFetcher, capSolverFetcher, routes, NewClearances(time.Hour))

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

func TestExtractStillFallsBackToCapSolverWhenTheBrowserIsFull(t *testing.T) {
	t.Parallel()
	shell := Document{Provider: ProviderTLS, StatusCode: 403, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><title>Just a moment</title><body><form id="challenge-form"></form></body></html>`}
	capSolverFetcher := &stubFetcher{document: usableDocument(ProviderCapSolver)}
	service := testService(&stubFetcher{document: shell}, &stubFetcher{err: ErrSaturated}, capSolverFetcher, nil)

	result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Provider != ProviderCapSolver || capSolverFetcher.calls != 1 {
		t.Errorf("Extract() provider = %q with %d CapSolver calls, want CapSolver once", result.Provider, capSolverFetcher.calls)
	}
}

func TestFailedExtractionSkipsTheBrowserOnRejectedCertificatesAndNamesTheLastEngine(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name         string
		httpErr      error
		wantChrome   int
		wantProvider Provider
	}{
		{name: "rejected certificate", httpErr: fmt.Errorf("http fetch: request: %w", x509.UnknownAuthorityError{}), wantChrome: 0, wantProvider: ProviderTLS},
		{name: "network error", httpErr: errors.New("http fetch: request: dial tcp: lookup example.com: no such host"), wantChrome: 1, wantProvider: ProviderPatchright},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			chrome := &stubFetcher{err: errors.New("patchright: render_failed: net::ERR_NAME_NOT_RESOLVED")}
			service := testService(&stubFetcher{err: test.httpErr}, chrome, nil, nil)

			result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if result.Outcome != "failed" || result.Provider != test.wantProvider || chrome.calls != test.wantChrome {
				t.Errorf("outcome %q provider %q with %d browser calls, want failed from %q with %d", result.Outcome, result.Provider, chrome.calls, test.wantProvider, test.wantChrome)
			}
		})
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
	dataDome := Document{Provider: ProviderTLS, StatusCode: 403, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><script>var dd={'rt':'c','t':'fe'}</script><script src="https://ct.captcha-delivery.com/c.js"></script></body></html>`}
	imperva := Document{Provider: ProviderTLS, StatusCode: 200, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><iframe src="/_Incapsula_Resource?SWUDNSAI=31&incident_id=1"></iframe></body></html>`}
	for _, test := range []struct {
		name          string
		http          Document
		solver        Document
		wantProvider  Provider
		wantChrome    int
		wantCapSolver int
	}{
		{name: "DataDome is solved before Chrome", http: dataDome, solver: usableDocument(ProviderCapSolver), wantProvider: ProviderCapSolver, wantChrome: 0, wantCapSolver: 1},
		{name: "a failed DataDome solve still tries Chrome", http: dataDome, solver: dataDome, wantProvider: ProviderPatchright, wantChrome: 1, wantCapSolver: 1},
		{name: "Imperva never reaches CapSolver", http: imperva, solver: usableDocument(ProviderCapSolver), wantProvider: ProviderPatchright, wantChrome: 1, wantCapSolver: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			chrome := &stubFetcher{document: imperva}
			if test.wantProvider == ProviderPatchright {
				chrome = &stubFetcher{document: usableDocument(ProviderPatchright)}
			}
			solver := &vendorSolver{stubFetcher: stubFetcher{document: test.solver}, vendors: []string{VendorCloudflare, VendorDataDome}}
			service := testService(&stubFetcher{document: test.http}, chrome, solver, nil)

			result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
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
	return NewService(httpFetcher, nil, nil, browserFetcher, capSolverFetcher, NewRoutes(time.Hour, protected), NewClearances(time.Hour))
}

func TestLightpandaRendersBeforeChrome(t *testing.T) {
	t.Parallel()
	shell := Document{Provider: ProviderTLS, StatusCode: 200, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><body><div id="root"></div><script src="/1.js"></script><script src="/2.js"></script><script src="/3.js"></script><script src="/4.js"></script></body></html>`}
	blocked := Document{Provider: ProviderTLS, StatusCode: 403, FinalURL: "https://example.com", Type: ContentHTML,
		HTML: `<html><title>Just a moment</title><body><form id="challenge-form" action="?__cf_chl_f_tk=x"></form></body></html>`}
	stillShell := shell
	stillShell.Provider = ProviderLightpanda
	for _, test := range []struct {
		name           string
		http           Document
		lightpanda     *stubFetcher
		wantProvider   Provider
		wantLightpanda int
		wantChrome     int
	}{
		{name: "rendered shell skips Chrome", http: shell, lightpanda: &stubFetcher{document: usableDocument(ProviderLightpanda)}, wantProvider: ProviderLightpanda, wantLightpanda: 1, wantChrome: 0},
		{name: "shell Lightpanda cannot render goes to Chrome", http: shell, lightpanda: &stubFetcher{document: stillShell}, wantProvider: ProviderPatchright, wantLightpanda: 1, wantChrome: 1},
		{name: "Lightpanda failure goes to Chrome", http: shell, lightpanda: &stubFetcher{err: errors.New("lightpanda: CouldntResolveHost")}, wantProvider: ProviderPatchright, wantLightpanda: 1, wantChrome: 1},
		{name: "blocked page skips Lightpanda", http: blocked, lightpanda: &stubFetcher{document: usableDocument(ProviderLightpanda)}, wantProvider: ProviderPatchright, wantLightpanda: 0, wantChrome: 1},
		{name: "client app keeps HTTP content when Lightpanda adds nothing", http: clientAppDocument(ProviderTLS, 10), lightpanda: &stubFetcher{document: clientAppDocument(ProviderLightpanda, 10)}, wantProvider: ProviderTLS, wantLightpanda: 1, wantChrome: 0},
		{name: "client app takes Lightpanda content that adds real text", http: clientAppDocument(ProviderTLS, 10), lightpanda: &stubFetcher{document: clientAppDocument(ProviderLightpanda, 40)}, wantProvider: ProviderLightpanda, wantLightpanda: 1, wantChrome: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			chrome := &stubFetcher{document: clientAppDocument(ProviderPatchright, 40)}
			routes := NewRoutes(time.Hour, nil)
			service := NewService(&stubFetcher{document: test.http}, nil, test.lightpanda, chrome, nil, routes, NewClearances(time.Hour))

			result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if result.Provider != test.wantProvider || test.lightpanda.calls != test.wantLightpanda || chrome.calls != test.wantChrome {
				t.Errorf("provider %q with lightpanda:%d chrome:%d calls, want %q with lightpanda:%d chrome:%d", result.Provider, test.lightpanda.calls, chrome.calls, test.wantProvider, test.wantLightpanda, test.wantChrome)
			}
			if got, ok := routes.Preferred("example.com"); test.wantProvider == ProviderLightpanda && ok {
				t.Errorf("route after Lightpanda success = %q, want none remembered", got)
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

func TestExtractLimitsContentUnlessMaxCharactersIsZero(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("a", DefaultMaxCharacters*2)
	document := Document{Provider: ProviderTLS, StatusCode: 200, FinalURL: "https://example.com/", Type: ContentText, Text: text}

	for _, test := range []struct {
		name    string
		options Options
		want    string
	}{
		{name: "default", options: DefaultOptions(), want: strings.Repeat("a", DefaultMaxCharacters) + "\n\n[truncated]"},
		{name: "custom", options: Options{MaxCharacters: 10}, want: strings.Repeat("a", 10) + "\n\n[truncated]"},
		{name: "unlimited", options: Options{}, want: text},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			service := testService(&stubFetcher{document: document}, nil, nil, nil)
			result, err := service.Extract(context.Background(), "https://example.com", test.options)
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if result.Content != test.want {
				t.Fatalf("content length = %d, want %d", len(result.Content), len(test.want))
			}
		})
	}

	if _, err := testService(&stubFetcher{document: document}, nil, nil, nil).Extract(context.Background(), "https://example.com", Options{MaxCharacters: -1}); err == nil {
		t.Fatal("Extract() accepted a negative MaxCharacters")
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

func TestThinScriptPageIsRenderedInTheBrowser(t *testing.T) {
	t.Parallel()
	httpFetcher := &stubFetcher{document: thinDocument(3)}
	browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}

	result, err := testService(httpFetcher, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Provider != ProviderPatchright || browserFetcher.calls != 1 {
		t.Fatalf("provider = %q, browser calls = %d; want patchright and 1 call", result.Provider, browserFetcher.calls)
	}
	if got := result.Attempts[0].Outcome; got != "thin" {
		t.Errorf("first attempt outcome = %q, want thin", got)
	}
}

func TestThinPageIsReturnedWhenTheBrowserCannotRenderIt(t *testing.T) {
	t.Parallel()
	httpFetcher := &stubFetcher{document: thinDocument(3)}
	browserFetcher := &stubFetcher{err: errors.New("browser unavailable")}

	result, err := testService(httpFetcher, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Outcome != "ok" || result.Provider != ProviderTLS || !strings.Contains(result.Content, "Short intro") {
		t.Fatalf("result = outcome %q provider %q content %q; want the HTTP content", result.Outcome, result.Provider, result.Content)
	}
	if len(result.Attempts) != 2 {
		t.Errorf("attempts = %d, want the thin HTTP attempt and the failed browser attempt", len(result.Attempts))
	}
}

func TestShortPageWithoutScriptsStaysOnHTTP(t *testing.T) {
	t.Parallel()
	httpFetcher := &stubFetcher{document: thinDocument(0)}
	browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}

	result, err := testService(httpFetcher, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Provider != ProviderTLS || browserFetcher.calls != 0 {
		t.Fatalf("provider = %q, browser calls = %d; want tls and no browser call", result.Provider, browserFetcher.calls)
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

func TestClientAppKeepsHTTPUnlessTheBrowserAddsMeaningfulContent(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name         string
		browser      Document
		wantProvider Provider
		wantRoute    bool
	}{
		{name: "browser finds more", browser: clientAppDocument(ProviderPatchright, 40), wantProvider: ProviderPatchright, wantRoute: true},
		{name: "browser finds less", browser: clientAppDocument(ProviderPatchright, 2), wantProvider: ProviderTLS, wantRoute: false},
		{name: "browser finds barely more", browser: clientAppDocument(ProviderPatchright, 12), wantProvider: ProviderTLS, wantRoute: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			routes := NewRoutes(time.Hour, nil)
			browserFetcher := &stubFetcher{document: test.browser}
			service := NewService(&stubFetcher{document: clientAppDocument(ProviderTLS, 10)}, nil, nil, browserFetcher, nil, routes, NewClearances(time.Hour))

			result, err := service.Extract(context.Background(), "https://example.com", Options{})
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if result.Provider != test.wantProvider || browserFetcher.calls != 1 {
				t.Errorf("provider = %q with %d browser calls, want %q after one render", result.Provider, browserFetcher.calls, test.wantProvider)
			}
			if _, remembered := routes.Preferred("example.com"); remembered != test.wantRoute {
				t.Errorf("patchright route remembered = %v, want %v", remembered, test.wantRoute)
			}
		})
	}
}

func TestClientAppHTTPContentSurvivesABrowserFailure(t *testing.T) {
	t.Parallel()
	capSolverFetcher := &stubFetcher{document: usableDocument(ProviderCapSolver)}
	service := testService(&stubFetcher{document: clientAppDocument(ProviderTLS, 10)}, &stubFetcher{err: errors.New("browser unavailable")}, capSolverFetcher, nil)

	result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Outcome != "ok" || result.Provider != ProviderTLS || capSolverFetcher.calls != 0 {
		t.Errorf("result = outcome %q provider %q with %d CapSolver calls; want the HTTP content and no CapSolver call", result.Outcome, result.Provider, capSolverFetcher.calls)
	}
}

func TestExtractRejectsUnknownModes(t *testing.T) {
	t.Parallel()
	service := testService(&stubFetcher{document: usableDocument(ProviderTLS)}, nil, nil, nil)
	if _, err := service.Extract(context.Background(), "https://example.com", Options{Mode: "everything"}); err == nil {
		t.Fatal("Extract() accepted an unknown mode")
	}
}

type scrollRecorder struct {
	document Document
	scrolls  []int
}

func (s *scrollRecorder) Fetch(ctx context.Context, _ string, _ Session) (Document, error) {
	s.scrolls = append(s.scrolls, ScrollFrom(ctx))
	return s.document, nil
}

func TestScrollReachesTheLoadersThatAskedForIt(t *testing.T) {
	t.Parallel()
	httpFetcher := &scrollRecorder{document: thinDocument(3)}
	browserFetcher := &scrollRecorder{document: usableDocument(ProviderPatchright)}

	options := DefaultOptions()
	options.Scroll = 9
	if _, err := testService(httpFetcher, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", options); err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if len(browserFetcher.scrolls) != 1 || browserFetcher.scrolls[0] != 9 {
		t.Fatalf("browser scroll = %v, want [9]", browserFetcher.scrolls)
	}

	browserFetcher.scrolls = nil
	if _, err := testService(&scrollRecorder{document: thinDocument(3)}, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", DefaultOptions()); err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if len(browserFetcher.scrolls) != 1 || browserFetcher.scrolls[0] != 0 {
		t.Fatalf("default browser scroll = %v, want [0]", browserFetcher.scrolls)
	}
}

func TestExtractRejectsScrollOutsideTheSupportedRange(t *testing.T) {
	t.Parallel()
	service := testService(&stubFetcher{document: usableDocument(ProviderTLS)}, nil, nil, nil)
	for _, steps := range []int{-1, MaximumScrollSteps + 1} {
		if _, err := service.Extract(context.Background(), "https://example.com", Options{Scroll: steps}); err == nil {
			t.Errorf("Extract() accepted scroll %d", steps)
		}
	}
	if _, err := service.Extract(context.Background(), "https://example.com", Options{Scroll: MaximumScrollSteps}); err != nil {
		t.Errorf("Extract() rejected scroll %d: %v", MaximumScrollSteps, err)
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

func TestRetryAfterRetriesThePlainFetchOnce(t *testing.T) {
	t.Parallel()
	limited := Document{Provider: ProviderTLS, StatusCode: 429, FinalURL: "https://example.com/", Type: ContentHTML, HTML: "<html><body>slow down</body></html>", Headers: map[string]string{"retry-after": "0"}}
	httpFetcher := &sequenceFetcher{documents: []Document{limited, usableDocument(ProviderTLS)}}
	browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}

	result, err := testService(httpFetcher, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Provider != ProviderTLS || httpFetcher.calls != 2 || browserFetcher.calls != 0 {
		t.Fatalf("provider %q with http:%d browser:%d calls, want tls after one retry", result.Provider, httpFetcher.calls, browserFetcher.calls)
	}
	if !strings.Contains(result.Attempts[0].Detail, "Retry-After") {
		t.Errorf("first attempt detail = %q, want the Retry-After wait noted", result.Attempts[0].Detail)
	}

	stillLimited := &sequenceFetcher{documents: []Document{limited}}
	result, err = testService(stillLimited, browserFetcher, nil, nil).Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if stillLimited.calls != 2 || result.Provider != ProviderPatchright {
		t.Errorf("provider %q after %d http calls, want one retry then the browser", result.Provider, stillLimited.calls)
	}
}

func TestRetryAfterWaits(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	deadlined, cancel := context.WithDeadline(context.Background(), now.Add(10*time.Second))
	defer cancel()
	for _, test := range []struct {
		name   string
		ctx    context.Context
		status int
		header string
		vendor string
		want   time.Duration
		ok     bool
	}{
		{name: "seconds", ctx: context.Background(), status: 429, header: "5", want: 5 * time.Second, ok: true},
		{name: "capped", ctx: context.Background(), status: 503, header: "600", want: maxRetryAfter, ok: true},
		{name: "date", ctx: context.Background(), status: 503, header: now.Add(20 * time.Second).Format(http.TimeFormat), want: 20 * time.Second, ok: true},
		{name: "past date", ctx: context.Background(), status: 429, header: now.Add(-time.Minute).Format(http.TimeFormat), want: 0, ok: true},
		{name: "beyond deadline", ctx: deadlined, status: 429, header: "30"},
		{name: "missing header", ctx: context.Background(), status: 429},
		{name: "invalid header", ctx: context.Background(), status: 429, header: "soon"},
		{name: "other status", ctx: context.Background(), status: 500, header: "5"},
		{name: "challenge", ctx: context.Background(), status: 503, header: "5", vendor: "cloudflare"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			document := Document{StatusCode: test.status, Headers: map[string]string{}}
			if test.header != "" {
				document.Headers["retry-after"] = test.header
			}
			got, ok := retryAfter(test.ctx, document, Verdict{Vendor: test.vendor}, now)
			if got != test.want || ok != test.ok {
				t.Errorf("retryAfter() = %s, %v; want %s, %v", got, ok, test.want, test.ok)
			}
		})
	}
}

func TestBlockedTLSRetriesAsAPlainClientBeforeTheBrowser(t *testing.T) {
	t.Parallel()
	forbidden := Document{Provider: ProviderTLS, StatusCode: 403, FinalURL: "https://example.com/", Type: ContentHTML, HTML: `<html><body><h1>Forbidden</h1></body></html>`}
	for _, test := range []struct {
		name         string
		plain        Document
		wantProvider Provider
		wantBrowser  int
	}{
		{name: "plain client gets the page", plain: usableDocument(ProviderPlain), wantProvider: ProviderPlain, wantBrowser: 0},
		{name: "plain client is blocked too", plain: forbidden, wantProvider: ProviderPatchright, wantBrowser: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			plainFetcher := &stubFetcher{document: test.plain}
			browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}
			service := NewService(&stubFetcher{document: forbidden}, plainFetcher, nil, browserFetcher, nil, NewRoutes(time.Hour, nil), NewClearances(time.Hour))

			result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
			if err != nil {
				t.Fatalf("Extract() error = %v", err)
			}
			if result.Outcome != "ok" || result.Provider != test.wantProvider || plainFetcher.calls != 1 || browserFetcher.calls != test.wantBrowser {
				t.Errorf("Extract() = %q via %q with plain:%d browser:%d, want ok via %q with plain:1 browser:%d", result.Outcome, result.Provider, plainFetcher.calls, browserFetcher.calls, test.wantProvider, test.wantBrowser)
			}
		})
	}
}

type toggleRecorder struct {
	document Document
	toggles  []bool
}

func (r *toggleRecorder) Fetch(ctx context.Context, _ string, _ Session) (Document, error) {
	r.toggles = append(r.toggles, TogglesFrom(ctx))
	return r.document, nil
}

func TestTogglesRenderInTheBrowserAndReturnVariants(t *testing.T) {
	t.Parallel()
	page := func(price string) string {
		return `<html><body><main><h1>Pricing</h1><p>The team plan costs ` + price + ` and includes every feature this product offers to growing teams.</p></main></body></html>`
	}
	rendered := usableDocument(ProviderPatchright)
	rendered.Variants = []Variant{{Label: "monthly", HTML: page("$10 per month")}, {Label: "annual", HTML: page("$100 per year")}}
	httpFetcher := &stubFetcher{document: usableDocument(ProviderTLS)}
	browserFetcher := &toggleRecorder{document: rendered}
	routes := NewRoutes(time.Hour, nil)
	service := NewService(httpFetcher, nil, nil, browserFetcher, nil, routes, NewClearances(time.Hour))

	options := DefaultOptions()
	options.Toggles = true
	result, err := service.Extract(context.Background(), "https://example.com", options)
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Provider != ProviderPatchright || httpFetcher.calls != 0 || len(browserFetcher.toggles) != 1 || !browserFetcher.toggles[0] {
		t.Fatalf("provider %q with http:%d browser toggles %v, want one toggled browser render", result.Provider, httpFetcher.calls, browserFetcher.toggles)
	}
	if len(result.Variants) != 2 || result.Variants[0].Label != "monthly" || !strings.Contains(result.Variants[0].Content, "$10 per month") || !strings.Contains(result.Variants[1].Content, "$100 per year") {
		t.Errorf("variants = %+v, want monthly and annual Markdown", result.Variants)
	}
	if got, ok := routes.Preferred("example.com"); ok {
		t.Errorf("route after a toggled render = %q, want none remembered", got)
	}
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

func TestFullExtractEscalatesToProxyOnBlock(t *testing.T) {
	t.Parallel()
	httpFetcher := &sequenceFetcher{documents: []Document{challengeDocument(ProviderTLS), usableDocument(ProviderTLS)}}
	browserFetcher := &stubFetcher{document: usableDocument(ProviderPatchright)}
	proxy := &recordingProxy{}
	service := testService(httpFetcher, browserFetcher, nil, nil).WithProxyFallback(proxy)
	result, err := service.Extract(context.Background(), "https://example.com", DefaultOptions())
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if result.Outcome != "ok" || result.Provider != ProviderTLS || httpFetcher.calls != 2 || browserFetcher.calls != 0 || len(proxy.hosts) != 1 {
		t.Errorf("outcome %q via %q with http:%d browser:%d proxied:%d", result.Outcome, result.Provider, httpFetcher.calls, browserFetcher.calls, len(proxy.hosts))
	}
	if result.Document.Verdict == nil || result.Document.Verdict.Kind != Accept {
		t.Errorf("Document.Verdict = %+v, want cached Accept verdict", result.Document.Verdict)
	}
}
