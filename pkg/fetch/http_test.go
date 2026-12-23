package fetch

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDirectFetchPoolsConnections(t *testing.T) {
	t.Parallel()

	var remotes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remotes = append(remotes, r.RemoteAddr)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Hello</h1></body></html>`))
	}))
	defer server.Close()

	client := NewHTTPClient("")
	for range 3 {
		doc, err := client.Fetch(context.Background(), server.URL+"/page", Session{})
		if err != nil {
			t.Fatalf("Fetch() error = %v", err)
		}
		if doc.StatusCode != http.StatusOK || !strings.Contains(doc.HTML, "Hello") {
			t.Fatalf("doc = %+v", doc)
		}
	}
	if len(remotes) != 3 || remotes[0] != remotes[1] || remotes[1] != remotes[2] {
		t.Errorf("remote addrs = %v, want connection reuse on direct pooled HTTP", remotes)
	}
}

func TestFetchReadsCompressedSitemapAndJavaScript(t *testing.T) {
	t.Parallel()

	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte(`<urlset><url><loc>https://example.test/a</loc></url></urlset>`)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	binary := append([]byte{0x1f, 0x8b}, make([]byte, 20)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sitemap.xml.gz":
			w.Header().Set("Content-Type", "application/x-gzip")
			_, _ = w.Write(compressed.Bytes())
		case "/archive.gz":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(binary)
		case "/app.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(`fetch("/api/items")`))
		}
	}))
	defer server.Close()

	tests := []struct {
		path     string
		wantType ContentType
		wantText string
	}{
		{"/sitemap.xml.gz", ContentText, `<urlset><url><loc>https://example.test/a</loc></url></urlset>`},
		{"/app.js", ContentText, `fetch("/api/items")`},
		{"/archive.gz", ContentUnknown, ""},
	}
	for _, test := range tests {
		document, err := NewHTTPClient("").Fetch(context.Background(), server.URL+test.path, Session{})
		if err != nil {
			t.Fatalf("Fetch(%s) error = %v", test.path, err)
		}
		if document.Type != test.wantType || document.Text != test.wantText {
			t.Errorf("Fetch(%s) = type %q text %q, want type %q text %q", test.path, document.Type, document.Text, test.wantType, test.wantText)
		}
	}
}

func TestSubmitPostsFormAndKeepsRedirectCookies(t *testing.T) {
	t.Parallel()

	var landed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/landing" {
			landed.Store(true)
			return
		}
		if err := request.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if request.Method != http.MethodPost || request.PostForm.Get("token") != "solved" || request.PostForm.Get("continue") != "/landing" {
			t.Errorf("request = %s %v", request.Method, request.PostForm)
		}
		if cookie, err := request.Cookie("session"); err != nil || cookie.Value != "browser" {
			t.Errorf("session cookie = %v, %v", cookie, err)
		}
		http.SetCookie(writer, &http.Cookie{Name: "exemption", Value: "granted", Path: "/"})
		http.Redirect(writer, request, "/landing", http.StatusFound)
	}))
	defer server.Close()

	form := Form{Method: "post", Action: server.URL + "/sorry/index", Values: url.Values{"token": {"solved"}, "continue": {"/landing"}}, Referer: server.URL + "/sorry/index"}
	session := Session{UserAgent: "Browser", Cookies: []Cookie{{Name: "session", Value: "browser"}}}
	document, err := NewHTTPClient("").Submit(context.Background(), form, session)
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if document.StatusCode != http.StatusFound {
		t.Errorf("status = %d, want %d", document.StatusCode, http.StatusFound)
	}
	if landed.Load() {
		t.Error("Submit() followed the redirect")
	}
	if !hasCookie(document.Session.Cookies, "exemption", "granted") || !hasCookie(document.Session.Cookies, "session", "browser") {
		t.Errorf("cookies = %#v, want exemption and session", document.Session.Cookies)
	}
}

func hasCookie(cookies []Cookie, name string, value string) bool {
	for _, cookie := range cookies {
		if cookie.Name == name && cookie.Value == value {
			return true
		}
	}
	return false
}

func TestFetchRecordsRedirectsAndReadsFeeds(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/moved", http.StatusMovedPermanently)
		case "/moved":
			http.Redirect(w, r, "/feed", http.StatusFound)
		case "/feed":
			w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
			_, _ = w.Write([]byte(`<rss><channel><title>News</title></channel></rss>`))
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		}
	}))
	defer server.Close()

	document, err := NewHTTPClient("").Fetch(context.Background(), server.URL+"/old", Session{})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	want := []string{server.URL + "/old", server.URL + "/moved", server.URL + "/feed"}
	if strings.Join(document.RedirectChain, " ") != strings.Join(want, " ") {
		t.Errorf("RedirectChain = %v, want %v", document.RedirectChain, want)
	}
	if document.Type != ContentText || !strings.Contains(document.Text, "<title>News</title>") {
		t.Errorf("feed = type %q text %q, want the RSS as text", document.Type, document.Text)
	}

	if _, err := NewHTTPClient("").Fetch(context.Background(), server.URL+"/loop", Session{}); err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Errorf("Fetch(redirect loop) error = %v, want the redirect limit", err)
	}
}
