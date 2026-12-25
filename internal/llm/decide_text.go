package llm

import (
	"strings"
	"unicode/utf8"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxSnippetChars = 200
	snippetContext  = 100
)

type snippet struct {
	url  string
	text string
	tag  string
}

func bodyMarkdown(page model.Page) string {
	text := cleanMarkdown(page.Markdown)
	cut := len(text)
	for _, marker := range []string{"\n## Header\n", "\n## Footer\n"} {
		if at := strings.LastIndex(text, marker); at >= 0 {
			cut = min(cut, at)
		}
	}
	return text[:cut]
}

func contentLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func around(text string, start int, end int, context int) string {
	from, to := max(start-context, 0), min(end+context, len(text))
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	for to < len(text) && !utf8.RuneStart(text[to]) {
		to++
	}
	return strings.TrimSpace(text[from:to])
}

func pagesFor(snapshot model.Snapshot, types map[string]int, order ...string) []model.Page {
	var pages []model.Page
	seen := map[string]bool{}
	for _, pageType := range order {
		for _, page := range pagesOf(snapshot, pageType, types[pageType]) {
			if address := pageURL(page); !seen[address] {
				seen[address] = true
				pages = append(pages, page)
			}
		}
	}
	return pages
}

func fit(snippets []snippet, budget int) []snippet {
	var kept []snippet
	seen := map[string]bool{}
	used := 0
	for _, entry := range snippets {
		entry.text = truncate(collapse(entry.text), maxSnippetChars)
		key := strings.ToLower(entry.text)
		if entry.text == "" || seen[key] || used+len(entry.text) > budget {
			continue
		}
		seen[key] = true
		used += len(entry.text)
		kept = append(kept, entry)
	}
	return kept
}

func snippetBundle(snippets []snippet) bundle {
	var content strings.Builder
	result := bundle{}
	for _, entry := range snippets {
		if result.home == "" {
			result.home = entry.url
		}
		content.WriteString("- " + entry.text + "\n")
		result.sections = append(result.sections, section{url: entry.url, text: collapse(entry.text)})
	}
	result.content = content.String()
	return result
}

func (b bundle) sourceOf(text string) string {
	lowered := strings.ToLower(text)
	for _, entry := range b.sections {
		if strings.Contains(strings.ToLower(entry.text), lowered) {
			return entry.url
		}
	}
	return b.home
}
