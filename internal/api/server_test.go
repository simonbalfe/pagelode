package api

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/simonbalfe/pagelode/pkg/fetch"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type apiFetcher struct{}

func (apiFetcher) Fetch(context.Context, string, fetch.Session) (fetch.Document, error) {
	return fetch.Document{
		Provider:   fetch.ProviderTLS,
		StatusCode: 200,
		FinalURL:   "https://example.com/",
		Type:       fetch.ContentHTML,
		HTML:       `<html><head><title>Example</title></head><body><main><h1>Example</h1><p>This is enough useful page content for the API extraction test to produce a successful result.</p></main></body></html>`,
	}, nil
}

func TestExtract(t *testing.T) {
	t.Parallel()

	routes := fetch.NewRoutes(time.Hour, nil)
	extractor := fetch.NewService(apiFetcher{}, nil, nil, nil, nil, routes, fetch.NewClearances(time.Hour))
	server := New(extractor, nil, fetch.NewLimiter(2, 2), routes, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))

	request := httptest.NewRequest(http.MethodPost, "/extract", bytes.NewBufferString(`{"url":"https://example.com"}`))
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", response.Code, response.Body.String())
	}
	var result fetch.Result
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Outcome != "ok" || result.Provider != fetch.ProviderTLS {
		t.Errorf("result = outcome %q provider %q, want ok/tls", result.Outcome, result.Provider)
	}
}

func TestExtractMaxChars(t *testing.T) {
	t.Parallel()

	routes := fetch.NewRoutes(time.Hour, nil)
	extractor := fetch.NewService(apiFetcher{}, nil, nil, nil, nil, routes, fetch.NewClearances(time.Hour))
	server := New(extractor, nil, fetch.NewLimiter(2, 2), routes, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, test := range []struct {
		name       string
		body       string
		wantStatus int
		wantCut    bool
	}{
		{name: "limited", body: `{"url":"https://example.com","maxChars":10}`, wantStatus: http.StatusOK, wantCut: true},
		{name: "unlimited", body: `{"url":"https://example.com","maxChars":0}`, wantStatus: http.StatusOK},
		{name: "negative", body: `{"url":"https://example.com","maxChars":-1}`, wantStatus: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			request := httptest.NewRequest(http.MethodPost, "/extract", bytes.NewBufferString(test.body))
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantStatus != http.StatusOK {
				return
			}
			var result fetch.Result
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got := strings.HasSuffix(result.Content, "[truncated]"); got != test.wantCut {
				t.Fatalf("truncated = %t, want %t; content = %q", got, test.wantCut, result.Content)
			}
		})
	}
}

func TestExtractRejectsUnknownMode(t *testing.T) {
	t.Parallel()

	routes := fetch.NewRoutes(time.Hour, nil)
	extractor := fetch.NewService(apiFetcher{}, nil, nil, nil, nil, routes, fetch.NewClearances(time.Hour))
	server := New(extractor, nil, fetch.NewLimiter(2, 2), routes, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))

	request := httptest.NewRequest(http.MethodPost, "/extract", bytes.NewBufferString(`{"url":"https://example.com","mode":"everything"}`))
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", response.Code, response.Body.String())
	}
}
