package browser

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type recorded struct {
	method        string
	path          string
	authorization string
	body          map[string]any
}

func fakeService(t *testing.T, status int, response string) (*httptest.Server, chan recorded) {
	t.Helper()
	requests := make(chan recorded, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var record recorded
		record.method = r.Method
		record.path = r.URL.Path
		record.authorization = r.Header.Get("Authorization")
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if len(data) > 0 {
			if err := json.Unmarshal(data, &record.body); err != nil {
				t.Errorf("request body %s: %v", data, err)
			}
		}
		requests <- record
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if _, err := io.WriteString(w, response); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server, requests
}

func newClient(t *testing.T, baseURL, token, proxyURL string) *Client {
	t.Helper()
	identities, err := NewIdentities(proxyURL, 1)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New([]string{baseURL}, token, 500*time.Millisecond, Slots{Patchright: 4, Lightpanda: 4}, identities)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestNewRejectsInvalidURL(t *testing.T) {
	for _, baseURL := range []string{"", "127.0.0.1:8090", "ftp://host", "http://"} {
		if _, err := New([]string{baseURL}, "", 0, Slots{Patchright: 4, Lightpanda: 4}, nil); err == nil {
			t.Errorf("New(%q) error = nil, want error", baseURL)
		}
	}
}

func TestRenderRequestBody(t *testing.T) {
	cookies := []fetch.Cookie{{Name: "sid", Value: "1", Domain: "example.org", Path: "/"}}
	server, requests := fakeService(t, http.StatusOK, `{"status_code":200}`)
	client := newClient(t, server.URL, "", "http://proxy:8080")
	client.identities.Escalate("example.org")
	if _, err := client.Fetch(context.Background(), "https://example.org/", fetch.Session{Cookies: cookies}); err != nil {
		t.Fatal(err)
	}
	record := <-requests
	if record.method != http.MethodPost || record.path != "/v1/render" {
		t.Errorf("request = %s %s, want POST /v1/render", record.method, record.path)
	}
	body := record.body
	if body["url"] != "https://example.org/" || body["wait_until"] != "domcontentloaded" || body["settle_challenge"] != true || body["proxy_url"] != "http://proxy:8080" || body["settle_ms"] != float64(500) {
		t.Errorf("body = %v", body)
	}
	if body["timeout_ms"] != float64(45000) {
		t.Errorf("timeout_ms = %v, want 45000", body["timeout_ms"])
	}
	if got, ok := body["cookies"].([]any); !ok || len(got) != 1 || got[0].(map[string]any)["name"] != "sid" {
		t.Errorf("cookies = %v, want sid cookie", body["cookies"])
	}
	if body["identity"] == nil {
		t.Errorf("body = %v, want an identity", body)
	}
}

func TestRenderTimeoutFollowsDeadline(t *testing.T) {
	server, requests := fakeService(t, http.StatusOK, `{"status_code":200}`)
	client := newClient(t, server.URL, "", "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := client.Fetch(ctx, "https://example.org/", fetch.Session{}); err != nil {
		t.Fatal(err)
	}
	record := <-requests
	got, _ := record.body["timeout_ms"].(float64)
	if got > 10000 || got < 9000 {
		t.Errorf("timeout_ms = %v, want about 10000", got)
	}

	short, cancelShort := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancelShort()
	if _, err := client.Fetch(short, "https://example.org/", fetch.Session{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Fetch() error = %v, want context.DeadlineExceeded", err)
	}
	if len(requests) != 0 {
		t.Errorf("requests sent = %d, want none", len(requests))
	}
}

func TestRenderDecodesDocument(t *testing.T) {
	server, _ := fakeService(t, http.StatusOK, `{"status_code":201,"final_url":"https://example.org/final","title":"Example","html":"<p>hi</p>","user_agent":"Agent/2","headers":{"cf-mitigated":"challenge"},"challenge":{"vendor":"datadome","url":"https://geo.captcha-delivery.com/captcha/?t=fe"},"cookies":[{"name":"new","value":"2"}]}`)
	client := newClient(t, server.URL, "", "")
	document, err := client.Fetch(context.Background(), "https://example.org/", fetch.Session{UserAgent: "Agent/1", Cookies: []fetch.Cookie{{Name: "old"}}})
	if err != nil {
		t.Fatal(err)
	}
	if document.Provider != fetch.ProviderPatchright || document.Type != fetch.ContentHTML || document.StatusCode != 201 || document.FinalURL != "https://example.org/final" || document.Title != "Example" || document.HTML != "<p>hi</p>" {
		t.Errorf("document = %+v", document)
	}
	if document.Session.UserAgent != "Agent/2" || len(document.Session.Cookies) != 1 || document.Session.Cookies[0].Name != "new" {
		t.Errorf("session = %+v, want Agent/2 with cookie new", document.Session)
	}
	if document.Headers["cf-mitigated"] != "challenge" || document.Challenge == nil || document.Challenge.Vendor != fetch.ChallengeDataDome || document.Challenge.URL != "https://geo.captcha-delivery.com/captcha/?t=fe" {
		t.Errorf("headers = %v, challenge = %+v; want the service's header and DataDome facts", document.Headers, document.Challenge)
	}
}

func TestRenderKeepsUserAgentWhenOmitted(t *testing.T) {
	server, _ := fakeService(t, http.StatusOK, `{"status_code":200}`)
	client := newClient(t, server.URL, "", "")
	document, err := client.Fetch(context.Background(), "https://example.org/", fetch.Session{UserAgent: "Agent/1"})
	if err != nil {
		t.Fatal(err)
	}
	if document.Session.UserAgent != "Agent/1" {
		t.Errorf("UserAgent = %q, want Agent/1", document.Session.UserAgent)
	}
}

func TestBearerToken(t *testing.T) {
	for _, test := range []struct {
		token string
		want  string
	}{{"", ""}, {"secret", "Bearer secret"}} {
		server, requests := fakeService(t, http.StatusOK, `{}`)
		client := newClient(t, server.URL, test.token, "")
		if _, err := client.Fetch(context.Background(), "https://example.org/", fetch.Session{}); err != nil {
			t.Fatal(err)
		}
		record := <-requests
		if record.authorization != test.want {
			t.Errorf("token %q: Authorization = %q, want %q", test.token, record.authorization, test.want)
		}
	}
}

func TestServiceErrors(t *testing.T) {
	for _, test := range []struct {
		name      string
		status    int
		body      string
		want      string
		saturated bool
	}{
		{name: "render failed", status: http.StatusBadGateway, body: `{"error":{"code":"render_failed","message":"net::ERR_NAME_NOT_RESOLVED"}}`, want: "patchright: render_failed: net::ERR_NAME_NOT_RESOLVED"},
		{name: "profile missing", status: http.StatusNotFound, body: `{"error":{"code":"profile_not_found","message":"profile member does not exist"}}`, want: "patchright: profile_not_found: profile member does not exist"},
		{name: "saturated", status: http.StatusTooManyRequests, body: `{"error":{"code":"saturated","message":"queue full"}}`, want: "patchright: saturated: queue full", saturated: true},
		{name: "rate limited by something else", status: http.StatusTooManyRequests, body: `{"error":{"code":"render_failed","message":"upstream rate limit"}}`, want: "patchright: render_failed: upstream rate limit"},
		{name: "undecodable 429", status: http.StatusTooManyRequests, body: `oops`, want: "patchright: http_429: Too Many Requests", saturated: true},
		{name: "undecodable", status: http.StatusInternalServerError, body: `oops`, want: "patchright: http_500: Internal Server Error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, _ := fakeService(t, test.status, test.body)
			client := newClient(t, server.URL, "", "")
			_, err := client.Fetch(context.Background(), "https://example.org/", fetch.Session{})
			if err == nil || !strings.HasPrefix(err.Error(), test.want) {
				t.Fatalf("Fetch() error = %v, want prefix %q", err, test.want)
			}
			if got := errors.Is(err, fetch.ErrSaturated); got != test.saturated {
				t.Errorf("errors.Is(err, fetch.ErrSaturated) = %t, want %t", got, test.saturated)
			}
		})
	}
}

func closedNode(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	return server.URL
}

func TestRenderFailsOverToReachableNode(t *testing.T) {
	live, requests := fakeService(t, http.StatusOK, `{"status_code":200}`)
	client, err := New([]string{closedNode(t), live.URL}, "", 0, Slots{Patchright: 1, Lightpanda: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for attempt := range 2 {
		document, err := client.Fetch(ctx, "https://example.org/", fetch.Session{})
		if err != nil {
			t.Fatalf("Fetch() attempt %d error = %v, want success on the reachable node", attempt, err)
		}
		if document.StatusCode != http.StatusOK {
			t.Errorf("attempt %d StatusCode = %d, want 200", attempt, document.StatusCode)
		}
	}
	if got, want := len(requests), 2; got != want {
		t.Errorf("renders on reachable node = %d, want %d", got, want)
	}
}

func TestRenderWithoutReachableNodeIsUnavailable(t *testing.T) {
	client, err := New([]string{closedNode(t), closedNode(t)}, "", 0, Slots{Patchright: 1, Lightpanda: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.recovery = 300 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, attempt := range []string{"nodes refuse connections", "nodes already marked down"} {
		_, err := client.Fetch(ctx, "https://example.org/", fetch.Session{})
		if !errors.Is(err, fetch.ErrUnavailable) {
			t.Errorf("%s: Fetch() error = %v, want fetch.ErrUnavailable", attempt, err)
		}
	}
}

func TestNodeSlotsBoundConcurrentRenders(t *testing.T) {
	var active, peak atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := active.Add(1)
		for {
			previous := peak.Load()
			if current <= previous || peak.CompareAndSwap(previous, current) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		active.Add(-1)
		if _, err := io.WriteString(w, `{"status_code":200}`); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	client, err := New([]string{server.URL}, "", 0, Slots{Patchright: 1, Lightpanda: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			if _, err := client.Fetch(ctx, "https://example.org/", fetch.Session{}); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if got, want := peak.Load(), int32(1); got != want {
		t.Errorf("peak concurrent renders on one node = %d, want %d", got, want)
	}
}

func TestRenderWaitsForRestartedNode(t *testing.T) {
	stopped := httptest.NewServer(http.NotFoundHandler())
	address := stopped.Listener.Addr().String()
	stopped.Close()
	client, err := New([]string{"http://" + address}, "", 0, Slots{Patchright: 1, Lightpanda: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	restarted := make(chan *http.Server, 1)
	go func() {
		time.Sleep(1500 * time.Millisecond)
		listener, err := net.Listen("tcp", address)
		if err != nil {
			restarted <- nil
			return
		}
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/healthz" {
				_, _ = w.Write([]byte(`{"ok":true}`))
				return
			}
			_, _ = w.Write([]byte(`{"status_code":200}`))
		})}
		restarted <- server
		_ = server.Serve(listener)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	document, err := client.Fetch(ctx, "https://example.org/", fetch.Session{})
	if server := <-restarted; server != nil {
		defer server.Close()
	} else {
		t.Skip("port was taken before the restart")
	}
	if err != nil {
		t.Fatalf("Fetch() error = %v, want success once the node is back", err)
	}
	if document.StatusCode != http.StatusOK {
		t.Errorf("StatusCode = %d, want 200", document.StatusCode)
	}
}
