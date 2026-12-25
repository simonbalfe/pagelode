package jsscan

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func urls(endpoints []Endpoint) []string {
	var out []string
	for _, endpoint := range endpoints {
		out = append(out, endpoint.URL)
	}
	return out
}

func TestEndpointURLs(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"empty", "", nil},
		{"no endpoints", `var a = "hello"; var b = 'world/x';`, nil},
		{"double quotes", `var u = "/api/v1/users";`, []string{"/api/v1/users"}},
		{"fetch single quotes", `fetch('/graphql', {method: 'POST'})`, []string{"/graphql"}},
		{"axios backtick without interpolation", "axios.get(`/items`)", []string{"/items"}},
		{"backtick interpolation becomes a parameter", "axios.get(`/items/${id}`)", []string{"/items/{param}"}},
		{"protocol relative string excluded", `load("//cdn.example.com/x.js")`, nil},
		{"mime values excluded", `h["Content-Type"] = "application/json"; a = "/application/json"; b = "/text/html"`, nil},
		{"mime-like prefix kept when real path", `get("/image/upload")`, []string{"/image/upload"}},
		{"spaces excluded", `x = "/a b"`, nil},
		{"braces excluded", `x = "/a/{id}"`, nil},
		{"backslash excluded", `{"u": "\/api\/v1"}`, nil},
		{"bare slash excluded", `s.split("/"); p = '/'`, nil},
		{"too long excluded", fmt.Sprintf(`x = "/%s"`, strings.Repeat("a", 200)), nil},
		{"max length kept", fmt.Sprintf(`x = "/%s"`, strings.Repeat("a", 199)), []string{"/" + strings.Repeat("a", 199)}},
		{
			name:   "static assets excluded",
			source: `a("/logo.png"); a("/a.JPG"); a("/x.jpeg"); a("/x.gif"); a("/i.svg"); a("/i.webp"); a("/favicon.ico"); a("/s.css"); a("/f.woff"); a("/f.woff2"); a("/f.ttf"); a("/m.js.map"); a("/v.mp4"); a("/logo.png?v=2")`,
			want:   nil,
		},
		{"js and html kept", `a("/app.js"); a("/page.html"); a("/v1.2/users")`, []string{"/app.js", "/page.html", "/v1.2/users"}},
		{"regex source excluded", "re = RegExp(`/v3/${a}/${b}$`); p = \"/a/(b|c)\"", nil},
		{"dot in directory not extension", `a("/files.png/list")`, []string{"/files.png/list"}},
		{"query and fragment kept", `a("/search?q=1&p=2"); a("/docs#intro")`, []string{"/search?q=1&p=2", "/docs#intro"}},
		{"duplicates removed in order", `a("/b"); a('/a'); a("/b"); a("/a")`, []string{"/b", "/a"}},
		{"json source", `{"self": "/api/me", "next": "/api/page/2", "name": "x"}`, []string{"/api/me", "/api/page/2"}},
		{"other quote inside literal", `a("/it's/fine")`, []string{"/it's/fine"}},
		{"unterminated ignored", `a("/api/open`, nil},
		{"multiline literal split by the katana regex", "a(\"/api/one\n/api/two\")", []string{"/api/one"}},
		{"absolute url", `const base = "https://api.shop.io/v2/orders?x=1"`, []string{"https://api.shop.io/v2/orders?x=1"}},
		{"reserved hosts excluded", `a("https://www.w3.org/2000/svg"); new URL("http://vinext.invalid/"); fetch("http://localhost:3000/api")`, nil},
		{"katana relative with directory", `x = "./api/list.json"; y = "data/feed.json"`, []string{"./api/list.json", "data/feed.json"}},
		{"katana bare file name excluded", `x = ["bot.php", "event.json", "chunk/abc.js"]`, nil},
		{"concatenation", `u = "/api/users/" + user.id + "/posts"`, []string{"/api/users/{param}/posts"}},
		{"base variable stripped", `u = config.apiBase + "/v1/teams"`, []string{"/v1/teams"}},
		{"parameter only excluded", "u = `/${a}/${b}`", nil},
		{"route parameters", `{source:"/docs/:path*.md",destination:"/api/docs/:slug"}`, []string{"/docs/{param}.md", "/api/docs/{param}"}},
		{"node modules excluded", `x = "/ROOT/node_modules/next/dist/compiled/process/"`, nil},
		{"data urls excluded", `fetch("data:application/json,{}"); fetch("javascript:void(0)")`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := urls(Endpoints(tt.source)); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Endpoints() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEndpointCalls(t *testing.T) {
	type found struct{ url, method, kind, call string }
	tests := []struct {
		name   string
		source string
		want   []found
	}{
		{"fetch default get", `fetch("/api/me")`, []found{{"/api/me", "GET", KindCall, "fetch"}}},
		{"fetch method", `window.fetch('/api/items', {headers: {"Content-Type": "application/json"}, method: "post", body})`, []found{{"/api/items", "POST", KindCall, "window.fetch"}}},
		{"fetch variable init unknown", `fetch("/api/items", options)`, []found{{"/api/items", "", KindCall, "fetch"}}},
		{"fetch template", "fetch(`/api/users/${id}/orders?page=${page}`)", []found{{"/api/users/{param}/orders?page={param}", "GET", KindCall, "fetch"}}},
		{"fetch concatenation", `fetch(API + "/v1/search?q=" + encodeURIComponent(q), {method:"GET"})`, []found{{"/v1/search?q={param}", "GET", KindCall, "fetch"}}},
		{"new request", `new Request("/api/upload", {method: "PUT"})`, []found{{"/api/upload", "PUT", KindCall, "Request"}}},
		{"axios verb", `axios.delete("/api/users/" + id)`, []found{{"/api/users/{param}", "DELETE", KindCall, "axios.delete"}}},
		{"axios config", `axios({url: "/api/report", method: "patch"})`, []found{{"/api/report", "PATCH", KindCall, "axios"}}},
		{"axios url and config", `axios("/api/report", {method: "post"})`, []found{{"/api/report", "POST", KindCall, "axios"}}},
		{"angular http", `$http.post("/api/save", data); $http({method: "DELETE", url: "/api/item/" + id})`, []found{{"/api/save", "POST", KindCall, "$http.post"}, {"/api/item/{param}", "DELETE", KindCall, "$http"}}},
		{"jquery ajax type", `$.ajax({url: "/cart/add", type: "POST", dataType: "json"})`, []found{{"/cart/add", "POST", KindCall, "$.ajax"}}},
		{"jquery get and post", `$.get("/api/a"); jQuery.post("/api/b", {x: 1}); $.getJSON("/api/c")`, []found{{"/api/a", "GET", KindCall, "$.get"}, {"/api/b", "POST", KindCall, "jQuery.post"}, {"/api/c", "GET", KindCall, "$.getJSON"}}},
		{"xhr open", `var x = new XMLHttpRequest(); x.open("POST", "/api/log", true)`, []found{{"/api/log", "POST", KindCall, "XMLHttpRequest.open"}}},
		{"client verbs", `ky.put("api/settings", {json}); this.http.get(environment.api + "/v1/profile"); got.post("https://api.acme.io/v1/hook")`, []found{{"api/settings", "PUT", KindCall, "ky.put"}, {"/v1/profile", "GET", KindCall, "this.http.get"}, {"https://api.acme.io/v1/hook", "POST", KindCall, "got.post"}}},
		{"map get ignored", `params.get("q"); headers.get("content-type")`, nil},
		{"websocket and event source", `new WebSocket("wss://rt.acme.io/socket"); new EventSource("/api/stream")`, []found{{"wss://rt.acme.io/socket", "GET", KindCall, "WebSocket"}, {"/api/stream", "GET", KindCall, "EventSource"}}},
		{"url with base", `new URL("/v2/me", "https://api.acme.io")`, []found{{"https://api.acme.io/v2/me", "", KindCall, "URL"}}},
		{"call and string merged", `const u = "/api/x"; fetch("/api/x", {method: "POST"})`, []found{{"/api/x", "POST", KindCall, "fetch"}}},
		{"two methods kept", `fetch("/api/x"); fetch("/api/x", {method: "DELETE"})`, []found{{"/api/x", "GET", KindCall, "fetch"}, {"/api/x", "DELETE", KindCall, "fetch"}}},
		{"string kind", `routes = {home: "/dashboard"}`, []found{{"/dashboard", "", KindString, ""}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []found
			for _, endpoint := range Endpoints(tt.source) {
				got = append(got, found{endpoint.URL, endpoint.Method, endpoint.Kind, endpoint.Call})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Endpoints() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestEndpointSnippet(t *testing.T) {
	got := Endpoints(`var a=1;fetch("/api/me",{method:"POST"});var b=2`)
	if len(got) != 1 || !strings.HasPrefix(got[0].Snippet, `fetch("/api/me"`) {
		t.Fatalf("snippet = %+v", got)
	}
}

func TestEndpointsLimit(t *testing.T) {
	var b strings.Builder
	for i := range 600 {
		fmt.Fprintf(&b, "a(\"/e/%d\");", i)
	}
	got := Endpoints(b.String())
	if len(got) != MaxEndpoints {
		t.Fatalf("len = %d, want %d", len(got), MaxEndpoints)
	}
	if got[0].URL != "/e/0" || got[MaxEndpoints-1].URL != "/e/499" {
		t.Fatalf("unexpected first/last: %q %q", got[0].URL, got[MaxEndpoints-1].URL)
	}
}

func TestLongLines(t *testing.T) {
	blob := `var data = "` + strings.Repeat("x", maxLineBytes) + `", p = "/api/in-blob";`
	code := `var f = function(){ return "/api/in-code" };` + strings.Repeat(" ", maxLineBytes)
	source := blob + "\n" + code + "\n" + `fetch("/api/short")`
	got := urls(Endpoints(source))
	want := []string{"/api/in-code", "/api/short"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Endpoints() = %q, want %q", got, want)
	}
	short := `var data = "` + strings.Repeat("x", maxLineBytes-100) + `", p = "/api/in-blob";`
	if got := urls(Endpoints(short)); !reflect.DeepEqual(got, []string{"/api/in-blob"}) {
		t.Fatalf("short line = %q", got)
	}
}

func TestSourceByteLimit(t *testing.T) {
	source := strings.Repeat("\n", MaxSourceBytes) + `fetch("/api/late")`
	if got := Endpoints(source); len(got) != 0 {
		t.Fatalf("Endpoints() past the byte limit = %+v", got)
	}
}

func TestLibraryScript(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://cdn.example.com/jquery.min.js", true},
		{"https://example.com/js/jquery-3.7.1.min.js", true},
		{"https://example.com/static/react-dom.production.min.js", true},
		{"https://example.com/_next/static/chunks/framework-2c79e2a64abdb08b.js", true},
		{"https://example.com/_next/static/chunks/webpack-59c5c889f52620d6.js", true},
		{"https://example.com/_next/static/chunks/polyfills-c67a75d1b6f99dc8.js", true},
		{"https://example.com/js/chunk-vendors.6e1a.js", true},
		{"https://example.com/static/js/vendors~main.2b4f.chunk.js", true},
		{"https://example.com/assets/lodash.js?v=3", true},
		{"https://example.com/_next/static/chunks/pages/_app-0b0b1e2a.js", false},
		{"https://example.com/_next/static/chunks/pages/index-8f3a2c.js", false},
		{"https://example.com/_next/static/chunks/pages/settings-1a2b.js", false},
		{"https://example.com/_next/static/chunks/app/layout-77.js", false},
		{"https://example.com/_next/static/chunks/1234-5678abcd.js", false},
		{"https://example.com/static/js/main.4f2a9c.js", false},
		{"https://example.com/static/js/2.4f2a9c.chunk.js", false},
		{"https://example.com/react/app.js", false},
		{"https://example.com/vendor/app-bundle.js", false},
		{"https://example.com/loading-abc.js", false},
		{"https://example.com/js/main.js", false},
		{"https://example.com/react.css", false},
	}
	for _, tt := range tests {
		if got := LibraryScript(tt.url); got != tt.want {
			t.Errorf("LibraryScript(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestScriptURLs(t *testing.T) {
	tests := []struct {
		name string
		html string
		base string
		want []string
	}{
		{"empty", "", "https://example.com/", nil},
		{"no scripts", "<p>hi</p>", "https://example.com/", nil},
		{"inline script ignored", "<script>var a=1</script>", "https://example.com/", nil},
		{
			name: "relative and absolute resolved",
			html: `<script src="/static/app.js"></script><script src="chunk.js"></script><script src="https://example.com/a.js"></script>`,
			base: "https://example.com/dir/page",
			want: []string{"https://example.com/static/app.js", "https://example.com/dir/chunk.js", "https://example.com/a.js"},
		},
		{
			name: "third party excluded",
			html: `<script src="https://cdn.other.com/x.js"></script><script src="//www.google-analytics.com/a.js"></script><script src="/own.js"></script>`,
			base: "https://example.com/",
			want: []string{"https://example.com/own.js"},
		},
		{
			name: "www stripped on either side",
			html: `<script src="https://www.example.com/a.js"></script><script src="https://example.com/b.js"></script>`,
			base: "https://example.com/",
			want: []string{"https://www.example.com/a.js", "https://example.com/b.js"},
		},
		{"same site subdomain included", `<script src="https://static.example.com/x.js"></script>`, "https://www.example.com/", []string{"https://static.example.com/x.js"}},
		{"app cdn included", `<script src="https://d111111abcdef8.cloudfront.net/app.js"></script>`, "https://example.com/", []string{"https://d111111abcdef8.cloudfront.net/app.js"}},
		{"libraries skipped", `<script src="/js/jquery.min.js"></script><script src="/_next/static/chunks/framework-1a.js"></script><script src="/app.js"></script>`, "https://example.com/", []string{"https://example.com/app.js"}},
		{
			name: "protocol relative same host",
			html: `<script src="//example.com/p.js"></script>`,
			base: "https://example.com/",
			want: []string{"https://example.com/p.js"},
		},
		{
			name: "duplicates removed",
			html: `<script src="/a.js"></script><script src="/a.js"></script><script src="/a.js#x"></script>`,
			base: "https://example.com/",
			want: []string{"https://example.com/a.js"},
		},
		{"empty and blank src ignored", `<script src=""></script><script src="  "></script>`, "https://example.com/", nil},
		{"non http scheme ignored", `<script src="javascript:alert(1)"></script><script src="data:text/javascript,1"></script>`, "https://example.com/", nil},
		{"malformed src ignored", `<script src="http://[::1"></script><script src="/ok.js"></script>`, "https://example.com/", []string{"https://example.com/ok.js"}},
		{"query preserved", `<script src="/a.js?v=3"></script>`, "https://example.com/", []string{"https://example.com/a.js?v=3"}},
		{"port ignored in host match", `<script src="https://example.com:8443/a.js"></script>`, "https://example.com/", []string{"https://example.com:8443/a.js"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScriptURLs(tt.html, mustURL(t, tt.base)); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ScriptURLs() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestScriptURLsNilBase(t *testing.T) {
	if got := ScriptURLs(`<script src="/a.js"></script>`, nil); got != nil {
		t.Fatalf("got %q, want nil", got)
	}
}

func TestScriptURLsLimit(t *testing.T) {
	var b strings.Builder
	for i := range 30 {
		fmt.Fprintf(&b, `<script src="/s%d.js"></script>`, i)
	}
	got := ScriptURLs(b.String(), mustURL(t, "https://example.com/"))
	if len(got) != MaxScripts {
		t.Fatalf("len = %d, want %d", len(got), MaxScripts)
	}
	if got[MaxScripts-1] != "https://example.com/s19.js" {
		t.Fatalf("last = %q", got[MaxScripts-1])
	}
}

func TestInline(t *testing.T) {
	got := Inline(`<script>fetch("/a")</script><script src="/x.js">ignored()</script><script type="application/json">{"u":"/b"}</script>`)
	if !strings.Contains(got, `fetch("/a")`) || !strings.Contains(got, `"/b"`) || strings.Contains(got, "ignored") {
		t.Fatalf("Inline() = %q", got)
	}
}
