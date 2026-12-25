package links

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	tokenSplit   = regexp.MustCompile(`[/\-_.]+`)
	fillers      = map[string]bool{"us": true, "our": true, "the": true, "page": true, "and": true, "&": true, "en": true}
	contentRoots = map[string]bool{"blog": true, "blogs": true, "news": true, "insights": true, "articles": true, "article": true, "resources": true, "press": true, "posts": true, "post": true, "category": true, "categories": true, "tag": true, "tags": true, "events": true, "changelog": true, "docs": true}
)

func pathTokens(raw string) [][]string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	segments := segmentsOf(parsed.Path)
	if len(segments) > 2 {
		segments = segments[:2]
	}
	var out [][]string
	for _, segment := range segments {
		out = append(out, segmentTokens(segment))
	}
	return out
}

func segmentTokens(segment string) []string {
	var tokens []string
	for _, token := range tokenSplit.Split(strings.ToLower(segment), -1) {
		if token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func pathText(raw string) string {
	var tokens []string
	for _, segment := range pathTokens(raw) {
		tokens = append(tokens, segment...)
	}
	return strings.Join(tokens, " ")
}

func segmentsOf(path string) []string {
	var out []string
	for _, segment := range strings.Split(path, "/") {
		if segment != "" {
			out = append(out, segment)
		}
	}
	return out
}

func tokensMatch(segments [][]string, keyword string) bool {
	want := strings.Fields(keyword)
	for s, tokens := range segments {
		strict := s == 1 && contentSection(segments[0])
		for i := 0; i+len(want) <= len(tokens); i++ {
			if covers(tokens, want, i, strict) {
				return true
			}
		}
	}
	return false
}

func contentSection(tokens []string) bool {
	for _, token := range tokens {
		if contentRoots[token] {
			return true
		}
	}
	return false
}

func covers(tokens, want []string, at int, strict bool) bool {
	for j, w := range want {
		if tokens[at+j] != w {
			return false
		}
	}
	if !strict {
		return true
	}
	for j, token := range tokens {
		if (j < at || j >= at+len(want)) && !fillers[token] {
			return false
		}
	}
	return true
}
