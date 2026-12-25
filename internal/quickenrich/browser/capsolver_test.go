package browser

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

type sessionFetcher struct {
	challenge fetch.Document
	session   fetch.Session
	calls     int
}

func (s *sessionFetcher) Fetch(_ context.Context, target string, session fetch.Session) (fetch.Document, error) {
	s.calls++
	s.session = session
	if s.calls == 1 && s.challenge.HTML != "" {
		document := s.challenge
		document.FinalURL = target
		return document, nil
	}
	return fetch.Document{
		Provider:   fetch.ProviderTLS,
		StatusCode: http.StatusOK,
		FinalURL:   target,
		Type:       fetch.ContentHTML,
		HTML:       "<html><body><main><p>solved</p></main></body></html>",
		Session: fetch.Session{
			UserAgent: "Bootstrap Browser",
			Cookies:   []fetch.Cookie{{Name: "bootstrap", Value: "cookie"}},
		},
	}, nil
}

func challengePage(status int, headers map[string]string, html string) fetch.Document {
	return fetch.Document{
		Provider:   fetch.ProviderTLS,
		StatusCode: status,
		Type:       fetch.ContentHTML,
		Headers:    headers,
		HTML:       html,
		Session:    fetch.Session{UserAgent: "Bootstrap Browser", Cookies: []fetch.Cookie{{Name: "bootstrap", Value: "cookie"}}},
	}
}

func capSolverServer(t *testing.T, solution string, check func(map[string]any)) (*httptest.Server, *int) {
	t.Helper()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		switch request.URL.Path {
		case "/createTask":
			check(payload["task"].(map[string]any))
			_, _ = writer.Write([]byte(`{"errorId":0,"taskId":"task-1"}`))
		case "/getTaskResult":
			_, _ = writer.Write([]byte(`{"errorId":0,"status":"ready","solution":` + solution + `}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func TestFetchSolvesCloudflareChallengeAndPassesSession(t *testing.T) {
	t.Parallel()
	server, requests := capSolverServer(t, `{"userAgent":"Solved Browser","cookies":{"cf_clearance":"clear"}}`, func(task map[string]any) {
		if task["type"] != "AntiCloudflareTask" || task["proxy"] != "http:proxy.example:8080:user:pass" || task["userAgent"] != "Bootstrap Browser" || task["html"] == "" {
			t.Errorf("task = %#v", task)
		}
	})
	downstream := &sessionFetcher{challenge: challengePage(http.StatusForbidden, map[string]string{"cf-mitigated": "challenge"}, `<html><title>Just a moment...</title><body><script src="/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1"></script></body></html>`)}
	api := NewCapSolverAPI("key", server.URL, false)
	api.pollWait = time.Millisecond
	client, err := NewCapSolver(api, "http://user:pass@proxy.example:8080", downstream, downstream)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	document, err := client.Fetch(context.Background(), "https://example.com/page", fetch.Session{})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if *requests != 2 || document.Provider != fetch.ProviderCapSolver || downstream.calls != 2 {
		t.Errorf("requests = %d, provider = %q, downstream calls = %d; want 2, capsolver, 2", *requests, document.Provider, downstream.calls)
	}
	if downstream.session.UserAgent != "Solved Browser" {
		t.Errorf("user agent = %q", downstream.session.UserAgent)
	}
	if len(downstream.session.Cookies) != 2 || downstream.session.Cookies[1].Name != "cf_clearance" {
		t.Errorf("cookies = %#v", downstream.session.Cookies)
	}
}

func TestFetchSolvesDataDomeCaptchaFromTheHTTPPage(t *testing.T) {
	t.Parallel()
	server, requests := capSolverServer(t, `{"cookie":"datadome=solved-value; Max-Age=31536000; Domain=.example.com; Path=/; Secure; SameSite=Lax"}`, func(task map[string]any) {
		captcha, err := url.Parse(task["captchaUrl"].(string))
		if task["type"] != "DatadomeSliderTask" || err != nil || captcha.Host != "geo.captcha-delivery.com" || captcha.Path != "/captcha/" {
			t.Errorf("task = %#v", task)
			return
		}
		query := captcha.Query()
		if query.Get("initialCid") != "AHrl==" || query.Get("hash") != "EB7A" || query.Get("cid") != "cookie-value" || query.Get("t") != "fe" || query.Get("s") != "59555" || query.Get("referer") != "https://example.com/page" {
			t.Errorf("captcha query = %v", query)
		}
		if task["userAgent"] != "Bootstrap Browser" || task["proxy"] != "http:proxy.example:8080:user:pass" {
			t.Errorf("task = %#v", task)
		}
	})
	html := `<html><body><script>var dd={'rt':'c','cid':'AHrl==','hsh':'EB7A','t':'fe','qp':'','s':59555,'e':'d45e','host':'geo.captcha-delivery.com','cookie':'cookie-value'}</script><script src="https://ct.captcha-delivery.com/c.js"></script></body></html>`
	downstream := &sessionFetcher{challenge: challengePage(http.StatusForbidden, map[string]string{"x-datadome": "protected"}, html)}
	api := NewCapSolverAPI("key", server.URL, false)
	api.pollWait = time.Millisecond
	client, err := NewCapSolver(api, "http://user:pass@proxy.example:8080", downstream, downstream)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := client.Fetch(context.Background(), "https://example.com/page", fetch.Session{}); err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if *requests != 2 || downstream.calls != 2 {
		t.Errorf("requests = %d, downstream calls = %d; want 2 and 2", *requests, downstream.calls)
	}
	if len(downstream.session.Cookies) != 2 || downstream.session.Cookies[1].Name != "datadome" || downstream.session.Cookies[1].Value != "solved-value" {
		t.Errorf("cookies = %#v", downstream.session.Cookies)
	}
}

func TestFetchSkipsTheSolverWhenNoChallengeIsServed(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name      string
		challenge fetch.Document
		wantErr   bool
	}{
		{name: "page loads on the solver IP"},
		{name: "DataDome banned the IP", challenge: challengePage(http.StatusForbidden, map[string]string{"x-datadome": "protected"}, `<html><body><script>var dd={'rt':'c','cid':'a','hsh':'b','t':'bv','s':1,'host':'geo.captcha-delivery.com','cookie':'c'}</script><script src="https://ct.captcha-delivery.com/c.js"></script></body></html>`), wantErr: true},
		{name: "Cloudflare firewall block", challenge: challengePage(http.StatusForbidden, map[string]string{"cf-ray": "abc"}, `<html><body><span class="cf-error-code">1020</span></body></html>`), wantErr: true},
		{name: "vendor CapSolver cannot solve", challenge: challengePage(http.StatusOK, nil, `<html><body><iframe src="/_Incapsula_Resource?SWUDNSAI=31&incident_id=1"></iframe></body></html>`), wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server, requests := capSolverServer(t, `{}`, func(map[string]any) {})
			downstream := &sessionFetcher{challenge: test.challenge}
			client, err := NewCapSolver(NewCapSolverAPI("key", server.URL, false), "http://user:pass@proxy.example:8080", downstream, downstream)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			_, err = client.Fetch(context.Background(), "https://example.com/page", fetch.Session{})
			if (err != nil) != test.wantErr || *requests != 0 {
				t.Errorf("error = %v with %d CapSolver requests, want error %v and no requests", err, *requests, test.wantErr)
			}
		})
	}
}

func TestNewIsDisabledWithoutCredentials(t *testing.T) {
	t.Parallel()

	client, err := NewCapSolver(NewCapSolverAPI("", "https://api.capsolver.com", false), "", &sessionFetcher{}, &sessionFetcher{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if client != nil {
		t.Errorf("New() = %#v, want nil", client)
	}
}

func TestSolverProxyRequiresAuthentication(t *testing.T) {
	t.Parallel()

	if _, err := solverProxy("http://proxy.example:8080"); err == nil {
		t.Fatal("solverProxy() error = nil")
	}
}

func TestRecaptchaRunsThroughTheGivenProxy(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		proxyURL  string
		wantType  string
		wantProxy string
	}{
		{name: "proxied", proxyURL: "http://user:pass@proxy.example:8080", wantType: "ReCaptchaV2Task", wantProxy: "http:proxy.example:8080:user:pass"},
		{name: "direct", wantType: "ReCaptchaV2TaskProxyLess"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var payload struct {
					Task map[string]any `json:"task"`
				}
				if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
					t.Errorf("decode request: %v", err)
				}
				if request.URL.Path == "/createTask" {
					proxy, _ := payload.Task["proxy"].(string)
					if payload.Task["type"] != test.wantType || proxy != test.wantProxy || payload.Task["recaptchaDataSValue"] != "data-s" {
						t.Errorf("task = %#v", payload.Task)
					}
					_, _ = writer.Write([]byte(`{"errorId":0,"taskId":"task-1"}`))
					return
				}
				_, _ = writer.Write([]byte(`{"errorId":0,"status":"ready","solution":{"gRecaptchaResponse":"token"}}`))
			}))
			defer server.Close()
			api := NewCapSolverAPI("key", server.URL, false)
			api.pollWait = time.Millisecond

			token, err := api.Recaptcha(context.Background(), RecaptchaTask{WebsiteURL: "https://www.google.com/sorry/index", WebsiteKey: "site", DataS: "data-s", ProxyURL: test.proxyURL})
			if err != nil {
				t.Fatalf("Recaptcha() error = %v", err)
			}
			if token != "token" {
				t.Errorf("Recaptcha() = %q, want token", token)
			}
		})
	}
}
