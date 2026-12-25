package discovery

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/jsscan"
)

const (
	maxScriptEndpoints  = 200
	maxScriptTotalBytes = 8 << 20
	scriptFetchTimeout  = 10 * time.Second
	scriptWorkers       = 4
	inlineScriptSource  = "inline"
	unverifiedStatus    = "unverified"
)

type ScriptEndpoint struct {
	URL      string `json:"url"`
	Host     string `json:"host"`
	Method   string `json:"method,omitempty"`
	Path     string `json:"path"`
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Call     string `json:"call,omitempty"`
	Source   string `json:"source"`
	Status   string `json:"status"`
	Snippet  string `json:"snippet,omitempty"`
}

type scriptSource struct {
	url  string
	body string
}

type scriptPlan struct {
	sources []scriptSource
	missing []string
	limited bool
}

var serverExtensions = map[string]struct{}{
	"json": {}, "php": {}, "aspx": {}, "ashx": {}, "asmx": {}, "action": {}, "do": {}, "jsp": {}, "cgi": {},
}

var assetExtensions = map[string]struct{}{
	"js": {}, "mjs": {}, "css": {}, "map": {}, "png": {}, "jpg": {}, "jpeg": {}, "gif": {}, "svg": {}, "webp": {}, "avif": {}, "ico": {},
	"woff": {}, "woff2": {}, "ttf": {}, "otf": {}, "eot": {}, "mp4": {}, "webm": {}, "mp3": {}, "wasm": {},
}

func (s *Service) WithScripts(fetcher fetch.Fetcher) *Service {
	s.scripts = fetcher
	return s
}

func planScripts(entries []fetch.Exchange, rawHTML string, page *url.URL) scriptPlan {
	var plan scriptPlan
	seen := map[string]bool{}
	consider := func(raw, body string) {
		parsed, err := url.Parse(raw)
		if err != nil {
			return
		}
		parsed.Fragment = ""
		key := parsed.String()
		if seen[key] {
			return
		}
		seen[key] = true
		if !jsscan.Allowed(parsed, page) || jsscan.LibraryScript(key) {
			return
		}
		if len(plan.sources)+len(plan.missing) >= jsscan.MaxScripts {
			plan.limited = true
			return
		}
		if body != "" {
			plan.sources = append(plan.sources, scriptSource{url: key, body: body})
			return
		}
		plan.missing = append(plan.missing, key)
	}
	for _, entry := range entries {
		if !scriptEntry(entry) || entry.Status >= 400 {
			continue
		}
		body := entry.ResponseBody
		if entry.Truncated {
			body = ""
		}
		consider(entry.URL, body)
	}
	for _, raw := range jsscan.ScriptURLs(rawHTML, page) {
		consider(raw, "")
	}
	if inline := jsscan.Inline(rawHTML); strings.TrimSpace(inline) != "" {
		plan.sources = append(plan.sources, scriptSource{url: inlineScriptSource, body: inline})
	}
	return plan
}

func scriptEntry(entry fetch.Exchange) bool {
	if strings.EqualFold(entry.ResourceType, "script") || strings.Contains(strings.ToLower(entry.MIMEType), "javascript") {
		return true
	}
	path := strings.ToLower(extractPath(entry.URL))
	return strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".mjs")
}

func (s *Service) loadScripts(ctx context.Context, urls []string) ([]scriptSource, int) {
	results := make([]scriptSource, len(urls))
	slots := make(chan struct{}, scriptWorkers)
	var workers sync.WaitGroup
	for i, target := range urls {
		workers.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			scriptCtx, cancel := context.WithTimeout(ctx, scriptFetchTimeout)
			defer cancel()
			document, err := s.scripts.Fetch(scriptCtx, target, fetch.Session{})
			if err != nil || document.StatusCode >= 400 {
				return
			}
			body := document.Text
			if body == "" {
				body = document.HTML
			}
			results[i] = scriptSource{url: target, body: body}
		})
	}
	workers.Wait()
	var loaded []scriptSource
	failed := 0
	for _, result := range results {
		if result.body == "" {
			failed++
			continue
		}
		loaded = append(loaded, result)
	}
	return loaded, failed
}

func harScripts(har HAR) ([]fetch.Exchange, string) {
	var entries []fetch.Exchange
	html := ""
	for _, item := range har.Log.Entries {
		mime := strings.ToLower(item.Response.Content.MIMEType)
		document := strings.EqualFold(item.ResourceType, "document") || item.ResourceType == "" && strings.Contains(mime, "html")
		entry := fetch.Exchange{URL: item.Request.URL, Method: item.Request.Method, Status: item.Response.Status, MIMEType: item.Response.Content.MIMEType, ResourceType: item.ResourceType}
		if !document && !scriptEntry(entry) {
			continue
		}
		body := item.Response.Content.Text
		switch item.Response.Content.Encoding {
		case "":
		case "base64":
			if len(body) > base64.StdEncoding.EncodedLen(jsscan.MaxSourceBytes) {
				body = ""
			} else if decoded, err := base64.StdEncoding.DecodeString(body); err == nil {
				body = string(decoded)
			} else {
				body = ""
			}
		default:
			body = ""
		}
		if len(body) > jsscan.MaxSourceBytes {
			body = body[:jsscan.MaxSourceBytes]
		}
		if document {
			if html == "" {
				html = body
			}
			continue
		}
		entry.ResponseBody = body
		entries = append(entries, entry)
	}
	return entries, html
}

func addScriptEndpoints(report *Report, page *url.URL, sources []scriptSource) {
	observed := map[string]bool{}
	for _, evidence := range report.Evidence {
		observed[strings.ToLower(extractHost(evidence.URL))+" "+pathKey(normalizeEntryPath(evidence.URL))] = true
	}
	groups := map[string][]int{}
	budget := maxScriptTotalBytes
	blocklist := defaultBlocklist()
	for _, source := range sources {
		if budget <= 0 {
			report.Warnings = append(report.Warnings, "script byte limit reached; some scripts were not scanned")
			break
		}
		body := source.body
		if len(body) > budget {
			body = body[:budget]
		}
		budget -= len(body)
		report.Summary.ScriptsScanned++
		label := inlineScriptSource
		if source.url != inlineScriptSource {
			label = sanitizeURL(source.url)
		}
		for _, found := range jsscan.Endpoints(body) {
			if len(report.ScriptEndpoints) >= maxScriptEndpoints {
				report.Warnings = append(report.Warnings, "script endpoint limit reached")
				report.Summary.ScriptEndpoints = len(report.ScriptEndpoints)
				return
			}
			endpoint, ok := scriptEndpoint(page, found, blocklist)
			if !ok {
				continue
			}
			key := endpoint.Host + " " + pathKey(endpoint.Path)
			if observed[key] {
				continue
			}
			endpoint.Source = label
			if merged := mergeScriptEndpoint(report, groups[key], endpoint); merged {
				continue
			}
			groups[key] = append(groups[key], len(report.ScriptEndpoints))
			report.ScriptEndpoints = append(report.ScriptEndpoints, endpoint)
		}
	}
	report.Summary.ScriptEndpoints = len(report.ScriptEndpoints)
}

var placeholderSegments = strings.NewReplacer("{id}", "{}", "{uuid}", "{}", "{hash}", "{}", jsscan.Placeholder, "{}")

func pathKey(path string) string {
	return placeholderSegments.Replace(strings.TrimSuffix(path, "/"))
}

func mergeScriptEndpoint(report *Report, positions []int, endpoint ScriptEndpoint) bool {
	if len(positions) == 0 {
		return false
	}
	if endpoint.Method == "" {
		return true
	}
	for _, position := range positions {
		existing := &report.ScriptEndpoints[position]
		if existing.Method == endpoint.Method {
			return true
		}
		if existing.Method == "" {
			existing.Method = endpoint.Method
			existing.Kind = endpoint.Kind
			existing.Call = endpoint.Call
			existing.Snippet = endpoint.Snippet
			existing.Protocol = endpoint.Protocol
			return true
		}
	}
	return false
}

func bareAPIPrefix(path string) bool {
	switch strings.Trim(path, "/") {
	case "api", "v1", "v2", "v3", "rest", "rpc", "data":
		return true
	}
	return false
}

func scriptEndpoint(page *url.URL, found jsscan.Endpoint, blocklist []string) (ScriptEndpoint, bool) {
	reference, err := url.Parse(found.URL)
	if err != nil {
		return ScriptEndpoint{}, false
	}
	resolved := page.ResolveReference(reference)
	resolved.Fragment = ""
	switch resolved.Scheme {
	case "http", "https", "ws", "wss":
	default:
		return ScriptEndpoint{}, false
	}
	host := strings.ToLower(resolved.Hostname())
	if host == "" || hostMatchesBlocklist(host, blocklist) {
		return ScriptEndpoint{}, false
	}
	path := strings.ToLower(resolved.Path)
	extension := ""
	if dot := strings.LastIndexByte(path, '.'); dot > strings.LastIndexByte(path, '/') {
		extension = path[dot+1:]
	}
	if _, asset := assetExtensions[extension]; asset {
		return ScriptEndpoint{}, false
	}
	_, server := serverExtensions[extension]
	socket := resolved.Scheme == "ws" || resolved.Scheme == "wss" || found.Call == "WebSocket"
	apiLike := socket || server || matchesRESTPath(path) || strings.Contains(path, "/graphql") || strings.Contains(path, "/data/") || found.Call == "EventSource"
	if found.Kind == jsscan.KindString && (!apiLike || bareAPIPrefix(path)) {
		return ScriptEndpoint{}, false
	}
	exchange := fetch.Exchange{URL: resolved.String(), Method: found.Method}
	if socket {
		exchange.ResourceType = "websocket"
	}
	if found.Call == "EventSource" {
		exchange.MIMEType = "text/event-stream"
	}
	protocol, _ := detectProtocol(exchange)
	if protocol == "http" && apiLike {
		protocol = "rest"
	}
	return ScriptEndpoint{
		URL:      strings.ReplaceAll(sanitizeURL(resolved.String()), "%7Bparam%7D", jsscan.Placeholder),
		Host:     host,
		Method:   found.Method,
		Path:     normalizeEntryPath(resolved.String()),
		Protocol: protocol,
		Kind:     found.Kind,
		Call:     found.Call,
		Status:   unverifiedStatus,
		Snippet:  found.Snippet,
	}, true
}

func (s *Service) scanPageScripts(ctx context.Context, report *Report, target string, document fetch.Document) {
	page, ok := scriptPage(document.FinalURL, target)
	if !ok {
		return
	}
	var entries []fetch.Exchange
	if document.Traffic != nil {
		entries = document.Traffic.Entries
	}
	plan := planScripts(entries, document.HTML, page)
	sources := plan.sources
	failed := 0
	if len(plan.missing) > 0 {
		if s.scripts == nil {
			report.Warnings = append(report.Warnings, "script fetching unavailable; only captured script bodies were scanned")
		} else {
			var loaded []scriptSource
			loaded, failed = s.loadScripts(ctx, plan.missing)
			sources = append(loaded, sources...)
		}
	}
	addScriptEndpoints(report, page, sources)
	scriptWarnings(report, plan, failed)
}

func scanHARScripts(report *Report, har HAR) {
	page, ok := scriptPage(report.Page.FinalURL, report.Page.URL)
	if !ok {
		return
	}
	entries, html := harScripts(har)
	plan := planScripts(entries, html, page)
	addScriptEndpoints(report, page, plan.sources)
	if len(plan.missing) > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf("%d scripts had no body in the HAR and were not scanned", len(plan.missing)))
	}
	scriptWarnings(report, plan, 0)
}

func scriptPage(candidates ...string) (*url.URL, bool) {
	for _, candidate := range candidates {
		parsed, err := url.Parse(candidate)
		if err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" {
			return parsed, true
		}
	}
	return nil, false
}

func scriptWarnings(report *Report, plan scriptPlan, failed int) {
	if plan.limited {
		report.Warnings = append(report.Warnings, fmt.Sprintf("script limit reached; at most %d scripts are scanned", jsscan.MaxScripts))
	}
	if failed > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf("%d scripts could not be loaded for scanning", failed))
	}
	if len(report.ScriptEndpoints) > 0 {
		report.Warnings = append(report.Warnings, "scriptEndpoints were found in JavaScript source and not observed in traffic; they are unverified")
	}
}
