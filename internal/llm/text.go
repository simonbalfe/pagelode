package llm

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	markdownImage = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	markdownLink  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	blankLines    = regexp.MustCompile(`\n{3,}`)
)

func cleanMarkdown(markdown string) string {
	text := markdownImage.ReplaceAllString(markdown, "")
	text = markdownLink.ReplaceAllString(text, "$1")
	return strings.TrimSpace(blankLines.ReplaceAllString(text, "\n\n"))
}

func collapse(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func truncate(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
