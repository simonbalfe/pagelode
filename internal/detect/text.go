package detect

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
	"golang.org/x/net/html"
)

var (
	spaces       = regexp.MustCompile(`\s+`)
	cookieLine   = regexp.MustCompile(`(?i)\b(cookies?|consent|gdpr|ccpa)\b.*\b(accept|reject|preferences|settings|allow|decline|manage)\b|\b(accept|reject|allow|decline|manage)\b.*\bcookies?\b`)
	privacyBlock = regexp.MustCompile(`(?i)^#+\s*(privacy policy|cookie policy|privacy notice)`)
	markdownLink = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	typography   = strings.NewReplacer("\u00a0", " ", "\u2010", "-", "\u2011", "-", "\u2012", "-", "\u2013", "-", "\u2014", "-", "\u2019", "'", "\u2018", "'", "\u201c", `"`, "\u201d", `"`)
	inlineTags   = map[string]bool{"span": true, "sup": true, "sub": true, "strong": true, "b": true, "em": true, "i": true, "small": true, "a": true, "label": true, "u": true, "mark": true, "abbr": true, "bdi": true, "data": true, "del": true, "s": true, "ins": true, "code": true, "font": true, "big": true}
)

func normalize(text string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(strings.ToLower(typography.Replace(text)), " "))
}

func extractPageText(page model.Page) string {
	var kept []string
	skipping := false
	for _, line := range strings.Split(page.Markdown, "\n") {
		if privacyBlock.MatchString(strings.TrimSpace(line)) {
			skipping = true
			continue
		}
		if skipping && strings.HasPrefix(strings.TrimSpace(line), "#") {
			skipping = false
		}
		if skipping || cookieLine.MatchString(line) {
			continue
		}
		kept = append(kept, line)
	}
	return normalize(strings.Join(kept, "\n"))
}

func snippet(text string, start int, end int) string {
	from, to := max(start-60, 0), min(end+60, len(text))
	for from > 0 && !utf8Start(text[from]) {
		from--
	}
	for to < len(text) && !utf8Start(text[to]) {
		to++
	}
	return strings.TrimSpace(text[from:to])
}

func utf8Start(b byte) bool {
	return b&0xC0 != 0x80
}

type textHit struct {
	snippet string
	matched string
}

func find(text string, pattern *regexp.Regexp) (textHit, bool) {
	location := pattern.FindStringSubmatchIndex(text)
	if location == nil {
		return textHit{}, false
	}
	return textHit{snippet: snippet(text, location[0], location[1]), matched: matchedText(text, pattern, location)}, true
}

type gatedRegexp struct {
	*regexp.Regexp
	gate textmatch.Pattern
}

func gated(expression string) gatedRegexp {
	return gatedRegexp{Regexp: regexp.MustCompile(expression), gate: textmatch.MustCompile(expression)}
}

func findFolded(text string, folded string, pattern gatedRegexp) (textHit, bool) {
	if !pattern.gate.MayMatch(folded) {
		return textHit{}, false
	}
	return find(text, pattern.Regexp)
}

func findWhereFolded(text string, folded string, pattern gatedRegexp, accept func(text string, start int, end int) bool) (textHit, bool) {
	if !pattern.gate.MayMatch(folded) {
		return textHit{}, false
	}
	return findWhere(text, pattern.Regexp, accept)
}

func findWhere(text string, pattern *regexp.Regexp, accept func(text string, start int, end int) bool) (textHit, bool) {
	for _, location := range pattern.FindAllStringSubmatchIndex(text, -1) {
		if accept(text, location[0], location[1]) {
			return textHit{snippet: snippet(text, location[0], location[1]), matched: matchedText(text, pattern, location)}, true
		}
	}
	return textHit{}, false
}

var (
	aspirationalLead = regexp.MustCompile(`(working\s+(towards?|on)|work(ing)?\s+to\s+(achieve|obtain|get)|pursuing|preparing\s+(for|to)|in\s+the\s+process\s+of|planning\s+(to|for)|plan\s+to|aiming\s+(for|to)|seeking|on\s+track\s+(to|for)|roadmap|upcoming|coming\s+soon|will\s+(soon\s+)?(be|become|achieve|obtain)|to\s+become|in\s+progress|underway)[^.!?]{0,40}$`)
	questionLead     = regexp.MustCompile(`\b(is\s+there|are\s+there|do\s+you|does\s+(it|the|your)|do\s+they|can\s+(i|we)|will\s+there|how\s+(long|much|do)|what\s+is|what's)\b[^.!?]{0,50}$`)
)

func notAspirational(text string, start int, _ int) bool {
	return !aspirationalLead.MatchString(text[max(start-80, 0):start])
}

func notQuestion(text string, start int, end int) bool {
	stop := strings.IndexAny(text[end:], ".!?")
	if stop < 0 || text[end+stop] != '?' {
		return true
	}
	begin := strings.LastIndexAny(text[:start], ".!?") + 1
	return !questionLead.MatchString(text[begin:start])
}

func nearby(text string, first *regexp.Regexp, second *regexp.Regexp, distance int) (textHit, bool) {
	others := second.FindAllStringSubmatchIndex(text, -1)
	if len(others) == 0 {
		return textHit{}, false
	}
	for _, match := range first.FindAllStringSubmatchIndex(text, -1) {
		for _, other := range others {
			if other[0] == match[0] && other[1] == match[1] {
				continue
			}
			if other[0] <= match[1]+distance && other[1] >= match[0]-distance {
				return textHit{
					snippet: snippet(text, min(match[0], other[0]), max(match[1], other[1])),
					matched: matchedText(text, first, match) + " + " + matchedText(text, second, other),
				}, true
			}
		}
	}
	return textHit{}, false
}

func matchedText(text string, pattern *regexp.Regexp, location []int) string {
	if group := pattern.SubexpIndex("word"); group > 0 && location[2*group] >= 0 {
		return text[location[2*group]:location[2*group+1]]
	}
	return strings.TrimSpace(text[location[0]:location[1]])
}

func words(phrases ...string) *regexp.Regexp {
	return regexp.MustCompile(wordsExpression(phrases...))
}

func wordsExpression(phrases ...string) string {
	quoted := make([]string, len(phrases))
	for i, phrase := range phrases {
		quoted[i] = strings.ReplaceAll(regexp.QuoteMeta(strings.ToLower(phrase)), `\ `, `\s+`)
	}
	return `(?i)(^|[^\pL\pN])(?P<word>` + strings.Join(quoted, "|") + `)($|[^\pL\pN])`
}

func proof(rule string, url string, text string, matched string) model.Proof {
	return model.Proof{URL: url, Snippet: clip(text, 300), Rule: rule, Matched: clip(strings.TrimSpace(matched), 120)}
}

func hitProof(rule string, url string, hit textHit) model.Proof {
	return proof(rule, url, hit.snippet, hit.matched)
}

func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8Start(text[end]) {
		end--
	}
	return text[:end]
}

func elementText(selection *goquery.Selection) string {
	return normalize(selection.Text())
}

func blockText(selection *goquery.Selection) string {
	var builder strings.Builder
	for _, node := range selection.Nodes {
		writeText(&builder, node)
	}
	return strings.TrimSpace(spaces.ReplaceAllString(builder.String(), " "))
}

func nodeText(node *html.Node) string {
	var builder strings.Builder
	writeText(&builder, node)
	return strings.TrimSpace(spaces.ReplaceAllString(builder.String(), " "))
}

func writeText(builder *strings.Builder, node *html.Node) {
	switch node.Type {
	case html.TextNode:
		builder.WriteString(node.Data)
		return
	case html.ElementNode:
		if skipText(node.Data) {
			return
		}
	}
	block := node.Type == html.ElementNode && !inlineTags[node.Data]
	if block {
		builder.WriteByte(' ')
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeText(builder, child)
	}
	if block {
		builder.WriteByte(' ')
	}
}

func skipText(tag string) bool {
	switch tag {
	case "script", "style", "noscript", "template", "svg", "head":
		return true
	}
	return false
}

func dedupeStrings(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, item := range list {
		item = strings.TrimSpace(item)
		key := strings.ToLower(item)
		if item == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}
