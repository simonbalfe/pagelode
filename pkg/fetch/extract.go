package fetch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/JohannesKaufmann/html-to-markdown"
	"github.com/JohannesKaufmann/html-to-markdown/plugin"
	"github.com/PuerkitoBio/goquery"
)

const (
	minimumArticleCharacters = 250
	minimumArticleCoverage   = 0.5
	decorativeCharacters     = 200
	maximumLinks             = 100
	maximumStructuredChars   = 2_500
)

type Mode string

const (
	ModeAuto    Mode = "auto"
	ModeArticle Mode = "article"
	ModeFull    Mode = "full"
)

func ParseMode(value string) (Mode, error) {
	switch mode := Mode(value); mode {
	case "", ModeAuto:
		return ModeAuto, nil
	case ModeArticle, ModeFull:
		return mode, nil
	default:
		return "", fmt.Errorf("extract: mode must be auto, article, or full")
	}
}

type Content struct {
	Content            string
	Links              []string
	Title              string
	ReadableCharacters int
	ScriptCount        int
}

func ExtractHTML(rawHTML string, baseURL string, mode Mode) (Content, error) {
	parsedURL, err := url.Parse(baseURL)
	if err != nil {
		return Content{}, fmt.Errorf("extract: parse base URL: %w", err)
	}
	document, err := goquery.NewDocumentFromReader(strings.NewReader(rawHTML))
	if err != nil {
		return Content{}, fmt.Errorf("extract: parse HTML: %w", err)
	}

	removeOverlays(document)
	title := normalized(document.Find("title").First().Text())
	body, err := bodyMarkdown(document, parsedURL, mode)
	if err != nil {
		return Content{}, err
	}
	structured := structuredData(document)
	content := body
	if structured != "" {
		content = structured
		if body != "" {
			content += "\n\n" + body
		}
	}

	return Content{
		Content:            tidy(content),
		Links:              sameSiteLinks(document, parsedURL),
		Title:              title,
		ReadableCharacters: len([]rune(body)),
		ScriptCount:        document.Find("script[src]").Length(),
	}, nil
}

func bodyMarkdown(document *goquery.Document, baseURL *url.URL, mode Mode) (string, error) {
	if mode == ModeFull {
		return fullMarkdown(document, baseURL)
	}
	article, articleCharacters := readabilityMarkdown(document, baseURL)
	if article == "" {
		return fullMarkdown(document, baseURL)
	}
	if mode == ModeAuto && float64(articleCharacters) < minimumArticleCoverage*float64(visibleCharacters(cleanedBody(document))) {
		full, err := fullMarkdown(document, baseURL)
		if err != nil {
			return "", err
		}
		if full != "" {
			return full, nil
		}
	}
	return article, nil
}

func readabilityMarkdown(document *goquery.Document, baseURL *url.URL) (string, int) {
	article, err := readability.FromDocument(document.Nodes[0], baseURL)
	if err != nil || article.Node == nil {
		return "", 0
	}
	var text bytes.Buffer
	if err := article.RenderText(&text); err != nil {
		return "", 0
	}
	characters := len([]rune(normalized(text.String())))
	if characters < minimumArticleCharacters {
		return "", 0
	}
	var readableHTML bytes.Buffer
	if err := article.RenderHTML(&readableHTML); err != nil {
		return "", 0
	}
	markdown, err := newConverter(baseURL).ConvertString(readableHTML.String())
	if err != nil {
		return "", 0
	}
	return tidy(markdown), characters
}

func removeOverlays(document *goquery.Document) {
	document.Find("dialog,[role=dialog],[role=alertdialog],[aria-modal=true]").Remove()
	document.Find("#onetrust-consent-sdk,#CybotCookiebotDialog,[id*=cookie-banner],[class*=cookie-banner],[class*=cookie-consent]").Remove()
}

func cleanedBody(document *goquery.Document) *goquery.Selection {
	selection := document.Find("body").First().Clone()
	selection.Find("nav,footer,header,aside,script,style,form,iframe,noscript,svg,link,meta,img").Remove()
	selection.Find("[hidden]").Remove()
	selection.Find("[aria-hidden=true]").Each(func(_ int, hidden *goquery.Selection) {
		if visibleCharacters(hidden) < decorativeCharacters {
			hidden.Remove()
		}
	})
	selection.Find(".cookie,.cookies,.advert,.advertisement,.social-share,.share-buttons").Remove()
	return selection
}

func visibleCharacters(selection *goquery.Selection) int {
	return len([]rune(normalized(selection.Text())))
}

func fullMarkdown(document *goquery.Document, baseURL *url.URL) (string, error) {
	selection := cleanedBody(document)
	if selection.Length() == 0 {
		return "", nil
	}
	html, err := selection.Html()
	if err != nil {
		return "", fmt.Errorf("extract: serialize cleaned HTML: %w", err)
	}
	markdown, err := newConverter(baseURL).ConvertString(html)
	if err != nil {
		return "", fmt.Errorf("extract: convert Markdown: %w", err)
	}
	return tidy(markdown), nil
}

func newConverter(baseURL *url.URL) *md.Converter {
	options := &md.Options{GetAbsoluteURL: func(_ *goquery.Selection, rawURL string, _ string) string {
		return absoluteURL(baseURL, rawURL)
	}}
	return md.NewConverter(baseURL.Host, true, options).Use(plugin.Table())
}

func absoluteURL(baseURL *url.URL, rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "data" {
		return rawURL
	}
	return baseURL.ResolveReference(parsed).String()
}

func sameSiteLinks(document *goquery.Document, baseURL *url.URL) []string {
	links := make(map[string]struct{})
	document.Find("a[href]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		href, ok := selection.Attr("href")
		if !ok {
			return true
		}
		parsed, err := url.Parse(href)
		if err != nil {
			return true
		}
		absolute := baseURL.ResolveReference(parsed)
		absolute.Fragment = ""
		if (absolute.Scheme == "http" || absolute.Scheme == "https") && strings.EqualFold(absolute.Host, baseURL.Host) {
			links[absolute.String()] = struct{}{}
		}
		return len(links) < maximumLinks
	})

	result := make([]string, 0, len(links))
	for link := range links {
		result = append(result, link)
	}
	sort.Strings(result)
	return result
}

func structuredData(document *goquery.Document) string {
	lines := make(map[string]struct{})
	document.Find(`script[type="application/ld+json"]`).Each(func(_ int, selection *goquery.Selection) {
		var value any
		if err := json.Unmarshal([]byte(selection.Text()), &value); err != nil {
			return
		}
		collectStructured(value, lines)
	})
	if description, ok := document.Find(`meta[name="description"],meta[property="og:description"]`).First().Attr("content"); ok {
		if value := normalized(description); value != "" {
			lines["Description: "+value] = struct{}{}
		}
	}
	if len(lines) == 0 {
		return ""
	}

	ordered := make([]string, 0, len(lines))
	for line := range lines {
		ordered = append(ordered, line)
	}
	sort.Strings(ordered)
	content := strings.Join(ordered, "\n")
	if len(content) > maximumStructuredChars {
		content = content[:maximumStructuredChars] + "…"
	}
	return "## Page structured data\n" + content
}

func collectStructured(value any, lines map[string]struct{}) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			collectStructured(item, lines)
		}
	case map[string]any:
		if graph, ok := typed["@graph"]; ok {
			collectStructured(graph, lines)
		}
		renderStructuredNode(typed, lines)
	}
}

func renderStructuredNode(node map[string]any, lines map[string]struct{}) {
	types := stringValues(node["@type"])
	for _, nodeType := range types {
		switch strings.ToLower(nodeType) {
		case "organization", "corporation", "localbusiness", "newsmediaorganization":
			facts := compactFacts(node, []string{"name", "foundingDate", "url"})
			if len(facts) > 0 {
				lines["Organization: "+strings.Join(facts, "; ")] = struct{}{}
			}
		case "product":
			facts := compactFacts(node, []string{"name", "sku", "description"})
			if len(facts) > 0 {
				lines["Product: "+strings.Join(facts, "; ")] = struct{}{}
			}
		case "faqpage":
			for _, question := range mapValues(node["mainEntity"]) {
				name := scalar(question["name"])
				answer := ""
				if accepted, ok := question["acceptedAnswer"].(map[string]any); ok {
					answer = scalar(accepted["text"])
				}
				if name != "" && answer != "" {
					lines["FAQ: "+name+" "+answer] = struct{}{}
				}
			}
		}
	}
}

func compactFacts(node map[string]any, keys []string) []string {
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		if value := scalar(node[key]); value != "" {
			result = append(result, key+": "+value)
		}
	}
	return result
}

func stringValues(value any) []string {
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}

func mapValues(value any) []map[string]any {
	switch typed := value.(type) {
	case map[string]any:
		return []map[string]any{typed}
	case []any:
		result := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if mapped, ok := item.(map[string]any); ok {
				result = append(result, mapped)
			}
		}
		return result
	default:
		return nil
	}
}

func scalar(value any) string {
	switch typed := value.(type) {
	case string:
		return normalized(strings.NewReplacer("<", " ", ">", " ").Replace(typed))
	case float64:
		return fmt.Sprintf("%g", typed)
	default:
		return ""
	}
}

func normalized(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func tidy(value string) string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	result := make([]string, 0, len(lines))
	empty := false
	for _, line := range lines {
		trimmed := strings.TrimRight(line, " \t")
		if strings.TrimSpace(trimmed) == "" {
			if empty {
				continue
			}
			empty = true
			result = append(result, "")
			continue
		}
		empty = false
		result = append(result, trimmed)
	}
	return strings.TrimSpace(strings.Join(result, "\n"))
}
