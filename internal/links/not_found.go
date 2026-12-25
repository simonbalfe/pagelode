package links

import "strings"

func SoftNotFound(title, h1 string) bool {
	for _, s := range []string{title, h1} {
		s = strings.ToLower(s)
		if strings.Contains(s, "not found") || strings.Contains(s, "404") {
			return true
		}
	}
	return false
}
