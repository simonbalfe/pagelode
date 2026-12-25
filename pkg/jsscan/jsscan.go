package jsscan

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	MaxEndpoints    = 500
	maxCallHead     = 64
	MaxSourceBytes  = 2 << 20
	maxEndpointLen  = 200
	maxLineBytes    = 32 << 10
	maxArgumentScan = 4 << 10
	maxTerms        = 16
	snippetBefore   = 40
	snippetBytes    = 160
	Placeholder     = "{param}"
	hole            = "\x00"
)

const (
	KindCall   = "call"
	KindString = "string"
)

type Endpoint struct {
	URL     string `json:"url"`
	Method  string `json:"method,omitempty"`
	Kind    string `json:"kind"`
	Call    string `json:"call,omitempty"`
	Snippet string `json:"snippet,omitempty"`
}

var (
	mimeLike = regexp.MustCompile(`(?i)^/(application|text|image|audio|video|font|multipart)/(json|xml|html|plain|javascript|css|csv|pdf|png|jpeg|gif|webp|svg\+xml|octet-stream|x-www-form-urlencoded|form-data|zip)$`)

	relativeEndpoints = regexp.MustCompile(`(?:"|'|\s)(((https?://[A-Za-z0-9_\-.]+(?:\:\d{1,5})?)+([\.]{1,2})?/[A-Za-z0-9/\-_\\.%]+(?:[\?|#][^"']+)?)|((\.{1,2}/)?[a-zA-Z0-9\-_/\\%]+\.(aspx?|js(?:on|p)?|html|php5?|action|do)(?:[\?|#][^"']+)?)|((\.{0,2}/)[a-zA-Z0-9\-_/\\%]+(?:/|\\)[a-zA-Z0-9\-_]{3,}(?:[\?|#][^"']+)?)|((\.{0,2})[a-zA-Z0-9\-_/\\%]{3,}/))(?:"|'|\s)`)

	literalStart = regexp.MustCompile("[\"'`](?:/|https?:|wss?:|\\.\\.?/)")

	methodKey = regexp.MustCompile(`(?:^|[{,\s])["']?(method|type)["']?\s*:\s*["'` + "`" + `]([A-Za-z]+)["'` + "`" + `]`)
	urlKey    = regexp.MustCompile(`(?:^|[{,\s])["']?url["']?\s*:\s*`)

	codeTokens = []string{"function", "=>", "fetch(", "return ", "XMLHttpRequest", "axios"}

	routeParam = regexp.MustCompile(`^:[A-Za-z_]\w*[*+?]?((?:\.\w+)?)$`)

	reservedHosts = []string{"invalid", "example", "test", "localhost", "local", "example.com", "example.org", "example.net"}
)

var staticExtensions = map[string]struct{}{
	"png": {}, "jpg": {}, "jpeg": {}, "gif": {}, "svg": {}, "webp": {}, "ico": {}, "avif": {},
	"css": {}, "woff": {}, "woff2": {}, "ttf": {}, "otf": {}, "eot": {}, "map": {}, "mp4": {}, "webm": {}, "mp3": {},
}

var serverExtensions = map[string]struct{}{
	"asp": {}, "aspx": {}, "ashx": {}, "asmx": {}, "json": {}, "jsp": {}, "html": {}, "php": {}, "php5": {}, "action": {}, "do": {}, "cgi": {},
}

var methods = map[string]struct{}{
	"GET": {}, "HEAD": {}, "OPTIONS": {}, "POST": {}, "PUT": {}, "PATCH": {}, "DELETE": {},
}

type callPattern struct {
	anchor   string
	re       *regexp.Regexp
	boundary bool
	handle   func(*scanner, []int)
}

var callPatterns = []callPattern{
	{"fetch", regexp.MustCompile(`^(fetch)()\s*\(`), true, fetchCall},
	{"new", regexp.MustCompile(`^(new\s+Request)()\s*\(`), true, fetchCall},
	{"new", regexp.MustCompile(`^(new\s+(?:URL|WebSocket|EventSource))()\s*\(`), true, constructorCall},
	{"axios", regexp.MustCompile(`^(axios(?:\s*\.\s*request)?)()\s*\(`), true, configCall},
	{"$http", regexp.MustCompile(`^(\$http)()\s*\(`), true, configCall},
	{".ajax", regexp.MustCompile(`^(\.ajax)()\s*\(`), false, configCall},
	{".getJSON", regexp.MustCompile(`^(\.getJSON)()\s*\(`), false, getCall},
	{".open", regexp.MustCompile(`^(\.open)\s*\(\s*["']((?i:GET|HEAD|OPTIONS|POST|PUT|PATCH|DELETE))["']\s*,`), false, openCall},
	{".get", regexp.MustCompile(`^(\.(get))\s*\(`), false, methodCall},
	{".post", regexp.MustCompile(`^(\.(post))\s*\(`), false, methodCall},
	{".put", regexp.MustCompile(`^(\.(put))\s*\(`), false, methodCall},
	{".patch", regexp.MustCompile(`^(\.(patch))\s*\(`), false, methodCall},
	{".delete", regexp.MustCompile(`^(\.(delete))\s*\(`), false, methodCall},
	{".del", regexp.MustCompile(`^(\.(del))\s*\(`), false, methodCall},
	{".head", regexp.MustCompile(`^(\.(head))\s*\(`), false, methodCall},
	{".options", regexp.MustCompile(`^(\.(options))\s*\(`), false, methodCall},
}

var qualifiers = []string{"window.", "self.", "globalThis."}

type located struct {
	at       int
	endpoint Endpoint
}

type scanner struct {
	source string
	found  []located
	keys   map[string]bool
	urls   map[string]bool
	spans  []span
}

type span struct {
	start int
	end   int
}

func Endpoints(source string) []Endpoint {
	s := &scanner{source: prepare(source), keys: map[string]bool{}, urls: map[string]bool{}}
	s.calls()
	for _, match := range literalStart.FindAllStringIndex(s.source, -1) {
		if s.full() {
			break
		}
		if s.covered(match[0]) {
			continue
		}
		if value, end, ok := parseValue(s.source, match[0]); ok {
			s.add(match[0], end, value, "", "", false)
		}
	}
	for _, match := range relativeEndpoints.FindAllStringSubmatchIndex(s.source, -1) {
		if s.full() {
			break
		}
		if s.covered(match[2]) {
			continue
		}
		value := s.source[match[2]:match[3]]
		s.add(match[2], match[3], value, "", "", bareServerPath(value))
	}
	sort.SliceStable(s.found, func(i, j int) bool { return s.found[i].at < s.found[j].at })
	endpoints := make([]Endpoint, len(s.found))
	for i, item := range s.found {
		endpoints[i] = item.endpoint
	}
	return endpoints
}

func (s *scanner) calls() {
	for _, pattern := range callPatterns {
		for offset := 0; offset < len(s.source) && !s.full(); {
			found := strings.Index(s.source[offset:], pattern.anchor)
			if found < 0 {
				break
			}
			at := offset + found
			offset = at + len(pattern.anchor)
			match := pattern.re.FindStringSubmatchIndex(s.source[at:min(len(s.source), at+maxCallHead)])
			if match == nil {
				continue
			}
			start := at
			if pattern.boundary {
				for _, qualifier := range qualifiers {
					if strings.HasSuffix(s.source[:start], qualifier) {
						start -= len(qualifier)
						break
					}
				}
				if start > 0 && (identifier(s.source[start-1]) || s.source[start-1] == '.') {
					continue
				}
			} else {
				start = receiver(s.source, at)
			}
			pattern.handle(s, []int{start, at + match[1], start, at + match[3], at + match[4], at + match[5]})
		}
	}
}

func prepare(source string) string {
	if len(source) > MaxSourceBytes {
		source = source[:MaxSourceBytes]
	}
	long := false
	for line := range strings.Lines(source) {
		if len(line) > maxLineBytes && !codeLine(line) {
			long = true
			break
		}
	}
	if !long {
		return source
	}
	var b strings.Builder
	b.Grow(len(source))
	for line := range strings.Lines(source) {
		if len(line) > maxLineBytes && !codeLine(line) {
			b.WriteByte('\n')
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}

func codeLine(line string) bool {
	for _, token := range codeTokens {
		if strings.Contains(line, token) {
			return true
		}
	}
	return false
}

func (s *scanner) full() bool {
	return len(s.found) >= MaxEndpoints
}

func (s *scanner) cover(start, end int) {
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].start >= start })
	s.spans = slices.Insert(s.spans, i, span{start: start, end: end})
}

func (s *scanner) covered(at int) bool {
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].start > at })
	for j := i - 1; j >= 0 && j >= i-8; j-- {
		if s.spans[j].end > at {
			return true
		}
	}
	return false
}

func (s *scanner) add(at, end int, value, method, call string, loose bool) {
	if s.full() {
		return
	}
	s.cover(at, end)
	value, ok := clean(value, call != "" || loose, call != "")
	if !ok {
		return
	}
	method = strings.ToUpper(method)
	kind := KindString
	if call != "" {
		kind = KindCall
	}
	key := value + " " + method
	if s.keys[key] || kind == KindString && s.urls[value] {
		return
	}
	s.keys[key] = true
	s.urls[value] = true
	s.found = append(s.found, located{at: at, endpoint: Endpoint{URL: value, Method: method, Kind: kind, Call: call, Snippet: snippet(s.source, at, end, kind)}})
}

func snippet(source string, at, end int, kind string) string {
	start := at
	if kind == KindString {
		start = max(0, at-snippetBefore)
	}
	end = min(len(source), max(end, at), start+snippetBytes)
	return strings.Join(strings.Fields(strings.ToValidUTF8(source[start:end], "")), " ")
}

func callName(s *scanner, match []int) string {
	return strings.Join(strings.Fields(s.source[match[2]:match[3]]), " ")
}

func receiver(source string, dot int) int {
	start := dot
	for start > 0 && dot-start < 40 && (identifier(source[start-1]) || source[start-1] == '.') {
		start--
	}
	return start
}

func fetchCall(s *scanner, match []int) {
	value, end, ok := parseValue(s.source, match[1])
	if !ok {
		return
	}
	method := "GET"
	if next := skipSpace(s.source, end); next < len(s.source) && s.source[next] == ',' {
		object, literal := objectBody(s.source, next+1)
		method = ""
		if literal {
			method = objectMethod(object, "GET")
		}
	}
	s.add(match[2], end, value, method, strings.TrimPrefix(callName(s, match), "new "), false)
}

func configCall(s *scanner, match []int) {
	name := callName(s, match)
	start := skipSpace(s.source, match[1])
	if start < len(s.source) && s.source[start] == '{' {
		object, literal := objectBody(s.source, start)
		if !literal {
			return
		}
		location := urlKey.FindStringIndex(object)
		if location == nil {
			return
		}
		value, _, ok := parseValue(object, location[1])
		if !ok {
			return
		}
		s.add(match[2], start+len(object), value, objectMethod(object, "GET"), name, false)
		return
	}
	value, end, ok := parseValue(s.source, start)
	if !ok {
		return
	}
	method := "GET"
	if next := skipSpace(s.source, end); next < len(s.source) && s.source[next] == ',' {
		object, literal := objectBody(s.source, next+1)
		method = ""
		if literal {
			method = objectMethod(object, "GET")
		}
	}
	s.add(match[2], end, value, method, name, false)
}

func getCall(s *scanner, match []int) {
	value, end, ok := parseValue(s.source, match[1])
	if ok {
		s.add(match[2], end, value, "GET", callName(s, match), false)
	}
}

func methodCall(s *scanner, match []int) {
	value, end, ok := parseValue(s.source, match[1])
	if !ok || !urlLike(value) {
		return
	}
	method := strings.ToUpper(s.source[match[4]:match[5]])
	if method == "DEL" {
		method = "DELETE"
	}
	s.add(match[2], end, value, method, callName(s, match), false)
}

func openCall(s *scanner, match []int) {
	value, end, ok := parseValue(s.source, match[1])
	if ok && urlLike(value) {
		s.add(match[2], end, value, s.source[match[4]:match[5]], "XMLHttpRequest.open", false)
	}
}

func constructorCall(s *scanner, match []int) {
	name := callName(s, match)
	value, end, ok := parseValue(s.source, match[1])
	if !ok {
		return
	}
	method := "GET"
	if strings.HasSuffix(name, "URL") {
		method = ""
		if !urlLike(value) {
			return
		}
		if next := skipSpace(s.source, end); next < len(s.source) && s.source[next] == ',' && strings.HasPrefix(value, "/") {
			if base, baseEnd, ok := parseValue(s.source, next+1); ok && !strings.Contains(base, hole) && strings.Contains(base, "://") {
				value = strings.TrimRight(base, "/") + value
				end = baseEnd
			}
		}
	}
	s.add(match[2], end, value, method, strings.TrimSpace(strings.TrimPrefix(name, "new")), false)
}

func urlLike(value string) bool {
	plain := strings.ReplaceAll(value, hole, "")
	return strings.HasPrefix(plain, "/") || strings.HasPrefix(plain, ".") || strings.Contains(plain, "://") || strings.ContainsAny(plain, "/?")
}

func objectMethod(object, fallback string) string {
	method, kind := "", ""
	for _, match := range methodKey.FindAllStringSubmatch(object, -1) {
		value := strings.ToUpper(match[2])
		if _, ok := methods[value]; !ok {
			continue
		}
		if match[1] == "method" || kind == "" {
			method, kind = value, match[1]
		}
	}
	if method == "" {
		return fallback
	}
	return method
}

func objectBody(source string, i int) (string, bool) {
	i = skipSpace(source, i)
	if i >= len(source) || source[i] != '{' {
		return "", false
	}
	end, ok := closePair(source, i)
	if !ok {
		return "", false
	}
	return source[i:end], true
}

func skipSpace(source string, i int) int {
	for i < len(source) {
		switch source[i] {
		case ' ', '\t', '\n', '\r', '\v', '\f':
			i++
		default:
			return i
		}
	}
	return i
}

func closePair(source string, i int) (int, bool) {
	limit := min(len(source), i+maxArgumentScan)
	depth := 0
	for j := i; j < limit; j++ {
		switch c := source[j]; c {
		case '"', '\'', '`':
			end, ok := skipString(source, j)
			if !ok {
				return 0, false
			}
			j = end - 1
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			depth--
			if depth == 0 {
				return j + 1, true
			}
		}
	}
	return 0, false
}

func skipString(source string, i int) (int, bool) {
	quote := source[i]
	limit := min(len(source), i+maxArgumentScan)
	for j := i + 1; j < limit; j++ {
		switch source[j] {
		case '\\':
			j++
		case quote:
			return j + 1, true
		case '\n':
			if quote != '`' {
				return 0, false
			}
		}
	}
	return 0, false
}

func parseValue(source string, i int) (string, int, bool) {
	var b strings.Builder
	literal := false
	for range maxTerms {
		i = skipSpace(source, i)
		if i >= len(source) {
			return "", i, false
		}
		switch c := source[i]; {
		case c == '"' || c == '\'':
			text, next, ok := quoted(source, i)
			if !ok {
				return "", i, false
			}
			b.WriteString(text)
			literal = true
			i = next
		case c == '`':
			text, next, ok := template(source, i)
			if !ok {
				return "", i, false
			}
			b.WriteString(text)
			literal = true
			i = next
		case identifier(c):
			next, ok := reference(source, i)
			if !ok {
				return "", i, false
			}
			b.WriteString(hole)
			i = next
		default:
			return "", i, false
		}
		next := skipSpace(source, i)
		if next < len(source) && source[next] == '+' && (next+1 >= len(source) || source[next+1] != '+' && source[next+1] != '=') {
			i = next + 1
			continue
		}
		if !literal {
			return "", next, false
		}
		return b.String(), next, true
	}
	return "", i, false
}

func quoted(source string, i int) (string, int, bool) {
	quote := source[i]
	limit := min(len(source), i+maxArgumentScan)
	for j := i + 1; j < limit; j++ {
		switch source[j] {
		case '\\':
			j++
		case '\n', '\r':
			return "", 0, false
		case quote:
			return source[i+1 : j], j + 1, true
		}
	}
	return "", 0, false
}

func template(source string, i int) (string, int, bool) {
	var b strings.Builder
	limit := min(len(source), i+maxArgumentScan)
	for j := i + 1; j < limit; j++ {
		switch c := source[j]; c {
		case '\\':
			if j+1 < limit {
				b.WriteByte(c)
				b.WriteByte(source[j+1])
			}
			j++
		case '\n', '\r':
			return "", 0, false
		case '`':
			return b.String(), j + 1, true
		case '$':
			if j+1 < limit && source[j+1] == '{' {
				end, ok := closePair(source, j+1)
				if !ok {
					return "", 0, false
				}
				b.WriteString(hole)
				j = end - 1
				continue
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return "", 0, false
}

func identifier(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func reference(source string, i int) (int, bool) {
	for i < len(source) {
		c := source[i]
		switch {
		case identifier(c):
			i++
		case c == '.':
			i++
		case c == '?' && i+1 < len(source) && source[i+1] == '.':
			i += 2
		case c == '(' || c == '[':
			end, ok := closePair(source, i)
			if !ok {
				return 0, false
			}
			i = end
		default:
			return i, true
		}
	}
	return i, true
}

func clean(value string, loose, call bool) (string, bool) {
	if strings.ContainsAny(value, "{}\\") || strings.ContainsFunc(value, isSpace) {
		return "", false
	}
	for strings.Contains(value, hole+hole) {
		value = strings.ReplaceAll(value, hole+hole, hole)
	}
	if strings.HasPrefix(value, hole) {
		rest := value[len(hole):]
		if !strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "//") {
			return "", false
		}
		value = rest
	}
	if !strings.ContainsFunc(strings.ReplaceAll(value, hole, ""), isLetter) {
		return "", false
	}
	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(value, "//"):
		if !call || !validHost(value[2:]) {
			return "", false
		}
	case strings.HasPrefix(value, "/"):
		if value == "/" {
			return "", false
		}
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "ws://"), strings.HasPrefix(lower, "wss://"):
		if !validHost(value[strings.Index(value, "://")+3:]) {
			return "", false
		}
	case strings.HasPrefix(value, "./"), strings.HasPrefix(value, "../"):
	default:
		if !loose || strings.Contains(value, ":") || strings.HasPrefix(value, hole) || !strings.ContainsAny(value, "/?.") {
			return "", false
		}
	}
	path := value
	if i := strings.Index(path, "://"); i >= 0 {
		rest := path[i+3:]
		path = "/"
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			path = rest[slash:]
		}
	}
	if mimeLike.MatchString(path) || !strings.HasPrefix(path, "/") && mimeLike.MatchString("/"+path) || staticAsset(path) || strings.Contains(path, "node_modules/") {
		return "", false
	}
	value = routeParams(value)
	value = strings.ReplaceAll(value, hole, Placeholder)
	if len(value) > maxEndpointLen || strings.ContainsAny(value, "^$|()[]*<>`") {
		return "", false
	}
	return value, true
}

func validHost(rest string) bool {
	host := rest
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	host = strings.ToLower(host)
	if host == "" || strings.Contains(host, hole) || host == "www.w3.org" || !strings.Contains(host, ".") {
		return false
	}
	for _, reserved := range reservedHosts {
		if host == reserved || strings.HasSuffix(host, "."+reserved) {
			return false
		}
	}
	return true
}

func routeParams(value string) string {
	end := len(value)
	if i := strings.IndexAny(value, "?#"); i >= 0 {
		end = i
	}
	segments := strings.Split(value[:end], "/")
	changed := false
	for i, segment := range segments {
		if match := routeParam.FindStringSubmatch(segment); match != nil {
			segments[i] = hole + match[1]
			changed = true
		}
	}
	if !changed {
		return value
	}
	return strings.Join(segments, "/") + value[end:]
}

func bareServerPath(value string) bool {
	if strings.HasPrefix(value, "/") || strings.HasPrefix(value, ".") || strings.Contains(value, "://") || !strings.Contains(value, "/") {
		return false
	}
	ext := extension(value)
	_, ok := serverExtensions[ext]
	return ok
}

func extension(value string) string {
	path := value
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	dot := strings.LastIndexByte(path, '.')
	if dot < 0 || dot < strings.LastIndexByte(path, '/') {
		return ""
	}
	return strings.ToLower(path[dot+1:])
}

func staticAsset(value string) bool {
	_, ok := staticExtensions[extension(value)]
	return ok
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\v' || r == '\f' || r == '\n' || r == '\r' || r == 0xA0
}

func isLetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}
