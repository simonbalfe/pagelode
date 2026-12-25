package detect

import "strings"

func cookieName(cookie string) string {
	name, _, _ := strings.Cut(cookie, "=")
	return strings.ToLower(strings.TrimSpace(name))
}
