package crawl

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

type placeholderRule struct {
	state   string
	pattern textmatch.Pattern
	title   bool
	words   int
}

var placeholderRules = []placeholderRule{
	{state: "default_page", pattern: textmatch.MustCompile(`\bwelcome to nginx\b`), words: 300},
	{state: "default_page", pattern: textmatch.MustCompile(`\bapache2 (?:ubuntu |debian |centos )?default page\b|\bapache http server test page\b|\btest page for the apache http server\b`), words: 600},
	{state: "default_page", pattern: textmatch.MustCompile(`^iis windows server$|^iis\d* windows|internet information services`), title: true},
	{state: "default_page", pattern: textmatch.MustCompile(`^it works!?$`), title: true},
	{state: "default_page", pattern: textmatch.MustCompile(`^it works!`), words: 30},
	{state: "default_page", pattern: textmatch.MustCompile(`\bfuture home of something quite cool\b|^default web site page$|\bcpanel\b.{0,80}\bdefault (?:web )?page\b|\bthere is no website configured at this address\b`), words: 400},
	{state: "default_page", pattern: textmatch.MustCompile(`\bweb server's default page\b|\bplesk\b.{0,80}\bdefault page\b|\bdomain default page\b`), words: 400},
	{state: "default_page", pattern: textmatch.MustCompile(`congratulations.{0,120}\blitespeed\b|\blitespeed web server\b.{0,80}(?:default page|successfully installed|is working)`), words: 400},
	{state: "coming_soon", pattern: textmatch.MustCompile(`\b(?:coming soon|under construction|launching soon|maintenance mode)\b`), title: true},
	{state: "coming_soon", pattern: textmatch.MustCompile(`\b(?:coming soon|under construction|launching soon|maintenance mode)\b`), words: 150},
}

var directoryTitle = regexp.MustCompile(`^index of /`)

func placeholderState(page parsed) (string, string) {
	title := strings.ToLower(page.title)
	text := strings.ToLower(page.text)
	foldedTitle := textmatch.Fold(title)
	foldedText := textmatch.Fold(text)
	if directoryTitle.MatchString(title) && (strings.Contains(text, "parent directory") || page.doc.Find("pre a[href],table a[href]").Length() > 0) {
		return "directory_listing", "title " + page.title
	}
	for _, rule := range placeholderRules {
		if findMatch(rule.pattern, title, foldedTitle) != "" {
			return rule.state, "title " + page.title
		}
		if !rule.title && page.words <= rule.words {
			if match := findMatch(rule.pattern, text, foldedText); match != "" {
				return rule.state, "text " + match
			}
		}
	}
	return "", ""
}

func findMatch(pattern textmatch.Pattern, text, folded string) string {
	bounds := pattern.FindStringIndex(text, folded)
	if bounds == nil {
		return ""
	}
	return text[bounds[0]:bounds[1]]
}
