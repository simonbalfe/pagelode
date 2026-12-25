package crawl

import (
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

func cookieNames(doc fetch.Document) []string {
	var names []string
	for _, cookie := range doc.Session.Cookies {
		if cookie.Name != "" && !slices.Contains(names, cookie.Name) {
			names = append(names, cookie.Name)
		}
	}
	for _, line := range strings.Split(fetch.HeaderValue(doc.Headers, "set-cookie"), "\n") {
		for _, part := range strings.Split(line, ", ") {
			name, _, ok := strings.Cut(part, "=")
			name = strings.TrimSpace(name)
			if !ok || name == "" || strings.ContainsAny(name, " ;") || isCookieAttribute(name) || slices.Contains(names, name) {
				continue
			}
			names = append(names, name)
		}
	}
	return names
}

func isCookieAttribute(name string) bool {
	switch strings.ToLower(name) {
	case "expires", "max-age", "domain", "path", "samesite", "secure", "httponly", "priority", "partitioned":
		return true
	}
	return false
}
