package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/pkg/discovery"
	"github.com/simonbalfe/pagelode/pkg/fetch"
)

type apiCapturer struct{ calls int }

func (c *apiCapturer) Capture(context.Context, string, fetch.Session, fetch.CaptureOptions) (fetch.Document, error) {
	c.calls++
	return fetch.Document{Provider: fetch.ProviderPatchright, Type: fetch.ContentHTML, Traffic: &fetch.Capture{Entries: []fetch.Exchange{{URL: "https://example.com/api/listings", Method: "GET", MIMEType: "application/json", ResponseBody: `{"items":[{"id":1}]}`}}}}, nil
}

func discoveryServer(capturer discovery.Capturer) *Server {
	return New(nil, discovery.New(capturer), fetch.NewLimiter(2, 2), fetch.NewRoutes(time.Hour, nil), time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestDiscoveryEndpoint(t *testing.T) {
	capture := &apiCapturer{}
	server := discoveryServer(capture)
	request := httptest.NewRequest(http.MethodPost, "/discover", bytes.NewBufferString(`{"url":"https://example.com","waitMs":100}`))
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var report discovery.Report
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Outcome != "ok" || len(report.Endpoints) != 1 || capture.calls != 1 {
		t.Errorf("report = %+v, capture calls = %d", report, capture.calls)
	}
}

func TestDiscoveryRejectsInvalidInput(t *testing.T) {
	for _, body := range []string{`{"url":"file:///etc/passwd"}`, `{"url":"https://example.com","waitMs":10001}`, `{"url":"https://example.com","unexpected":true}`, `{"url":"https://example.com"} {}`, `{"har":{"log":{"entries":[]}}}`} {
		capture := &apiCapturer{}
		server := discoveryServer(capture)
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/discover", bytes.NewBufferString(body)))
		if response.Code != http.StatusBadRequest || capture.calls != 0 {
			t.Errorf("body %s: status = %d calls = %d, want 400/0", body, response.Code, capture.calls)
		}
	}
}

func TestDiscoverHARAcceptsStandardMetadata(t *testing.T) {
	capture := &apiCapturer{}
	server := discoveryServer(capture)
	body := `{"har":{"log":{"version":"1.2","creator":{"name":"Chrome"},"entries":[{"time":1,"request":{"url":"https://example.com/api","method":"GET","httpVersion":"HTTP/1.1"},"response":{"status":200,"content":{"mimeType":"application/json","text":"{\"items\":[]}"}}}]}}}`
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/discover", bytes.NewBufferString(body)))
	if response.Code != http.StatusOK || capture.calls != 0 {
		t.Errorf("status = %d calls = %d body = %s, want 200/0", response.Code, capture.calls, response.Body.String())
	}
}

func TestDiscoveryAPIVerbosity(t *testing.T) {
	for _, verbose := range []bool{false, true} {
		body, err := json.Marshal(discovery.Request{URL: "example.com", Verbose: verbose})
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		discoveryServer(&apiCapturer{}).Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/discover", bytes.NewReader(body)))
		if response.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
		if got := bytes.Contains(response.Body.Bytes(), []byte(`"evidence"`)); got != verbose {
			t.Errorf("verbose=%t evidence present=%t", verbose, got)
		}
	}
}

func TestDiscoverHARScripts(t *testing.T) {
	body := `{"scripts":true,"url":"https://shop.acme.io/","har":{"log":{"entries":[{"_resourceType":"script","request":{"url":"https://shop.acme.io/app.js","method":"GET"},"response":{"status":200,"content":{"mimeType":"application/javascript","text":"axios.delete(\"/api/cart/\" + id)"}}}]}}}`
	response := httptest.NewRecorder()
	discoveryServer(&apiCapturer{}).Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/discover", bytes.NewBufferString(body)))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", response.Code, response.Body.String())
	}
	var report discovery.Report
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.ScriptEndpoints) != 1 || report.ScriptEndpoints[0].Method != "DELETE" || report.ScriptEndpoints[0].Path != "/api/cart/{param}" {
		t.Errorf("scriptEndpoints = %+v", report.ScriptEndpoints)
	}
}
