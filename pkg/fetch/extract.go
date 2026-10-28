package fetch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/JohannesKaufmann/html-to-markdown"
	"github.com/JohannesKaufmann/html-to-markdown/plugin"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

const (
	minimumArticleCharacters = 250
	minimumArticleRetention  = 0.8
	decorativeCharacters     = 200
	boilerplateFormChars     = 500
	maximumLinks             = 100
	maximumStructuredChars   = 2_500
	imageTokenFormat         = " PAGELODEIMG%dALT "
	headerSelector           = "header,[role=banner],nav,[role=navigation]"
	headerExcluded           = "footer,[role=contentinfo],main,[role=main],article"
	footerSelector           = "footer,[role=contentinfo]"
	footerExcluded           = "main,[role=main],article"
)

var imageToken = regexp.MustCompile(`PAGELODEIMG(\d+)ALT`)

type MarkdownOptions struct {
	Mode       Mode
	ImageAlt   bool
	KeepChrome bool
}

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
	Chrome             string
	Title              string
	ReadableCharacters int
	ScriptCount        int
}

func ExtractHTML(rawHTML string, baseURL string, options MarkdownOptions) (Content, error) {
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
	var alts []string
	if options.ImageAlt {
		alts = tokenizeImages(document)
	}
	chrome := ""
	if options.KeepChrome {
		chrome = chromeSections(document)
	}
	body, err := bodyMarkdown(document, parsedURL, options.Mode)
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
	content = tidy(content)
	if alts != nil {
		content = restoreImages(content, alts)
		chrome = restoreImages(chrome, alts)
	}

	return Content{
		Content:            strings.TrimSpace(content),
		Links:              sameSiteLinks(document, parsedURL),
		Chrome:             chrome,
		Title:              title,
		ReadableCharacters: len([]rune(body)),
		ScriptCount:        document.Find("script[src]").Length(),
	}, nil
}

func tokenizeImages(document *goquery.Document) []string {
	alts := []string{}
	document.Find("img[alt]").Each(func(_ int, image *goquery.Selection) {
		alt, _ := image.Attr("alt")
		alt = normalized(alt)
		if alt == "" {
			return
		}
		image.ReplaceWithHtml(fmt.Sprintf(imageTokenFormat, len(alts)))
		alts = append(alts, alt)
	})
	return alts
}

func restoreImages(content string, alts []string) string {
	return imageToken.ReplaceAllStringFunc(content, func(token string) string {
		index, err := strconv.Atoi(imageToken.FindStringSubmatch(token)[1])
		if err != nil || index >= len(alts) {
			return ""
		}
		return "[img: " + alts[index] + "]"
	})
}

func chromeSections(document *goquery.Document) string {
	var builder strings.Builder
	if header := regionText(document, headerSelector, headerExcluded); header != "" {
		builder.WriteString("\n\n## Header\n\n")
		builder.WriteString(header)
	}
	if footer := regionText(document, footerSelector, footerExcluded); footer != "" {
		builder.WriteString("\n\n## Footer\n\n")
		builder.WriteString(footer)
	}
	return builder.String()
}

func regionText(document *goquery.Document, selector string, excluded string) string {
	var pieces []string
	seen := make(map[string]bool)
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			if piece := normalized(node.Data); piece != "" && !seen[piece] {
				seen[piece] = true
				pieces = append(pieces, piece)
			}
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	document.Find(selector).Each(func(_ int, region *goquery.Selection) {
		if region.ParentsFiltered(selector).Length() > 0 || region.ParentsFiltered(excluded).Length() > 0 {
			return
		}
		clone := region.Clone()
		clone.Find("script,style,noscript,svg,template,iframe").Remove()
		for _, node := range clone.Nodes {
			walk(node)
		}
	})
	return strings.Join(pieces, " | ")
}
func bodyMarkdown(document *goquery.Document, baseURL *url.URL, mode Mode) (string, error) {
	if mode == ModeFull {
		return fullMarkdown(document, baseURL)
	}
	article, articleText := readabilityMarkdown(document, baseURL)
	if article == "" {
		return fullMarkdown(document, baseURL)
	}
	if mode == ModeArticle {
		return article, nil
	}
	full, err := fullMarkdown(document, baseURL)
	if err != nil {
		return "", err
	}
	if len(full) < len(article) && retained(articleText, full) < minimumArticleRetention {
		return article, nil
	}
	return full, nil
}

func retained(text string, within string) float64 {
	available := make(map[string]struct{})
	for _, word := range tokens(within) {
		available[word] = struct{}{}
	}
	words := tokens(text)
	if len(words) == 0 {
		return 1
	}
	found := 0
	for _, word := range words {
		if _, ok := available[word]; ok {
			found++
		}
	}
	return float64(found) / float64(len(words))
}

func tokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func readabilityMarkdown(document *goquery.Document, baseURL *url.URL) (string, string) {
	article, err := readability.FromDocument(document.Nodes[0], baseURL)
	if err != nil || article.Node == nil {
		return "", ""
	}
	var text bytes.Buffer
	if err := article.RenderText(&text); err != nil {
		return "", ""
	}
	plain := normalized(text.String())
	if len([]rune(plain)) < minimumArticleCharacters {
		return "", ""
	}
	var readableHTML bytes.Buffer
	if err := article.RenderHTML(&readableHTML); err != nil {
		return "", ""
	}
	markdown, err := newConverter(baseURL).ConvertString(readableHTML.String())
	if err != nil {
		return "", ""
	}
	return tidy(markdown), plain
}

func removeOverlays(document *goquery.Document) {
	document.Find("dialog,[role=dialog],[role=alertdialog],[aria-modal=true]").Remove()
	document.Find("#onetrust-consent-sdk,#CybotCookiebotDialog,[id*=cookie-banner],[class*=cookie-banner],[class*=cookie-consent]").Remove()
}

func cleanedBody(document *goquery.Document) *goquery.Selection {
	selection := document.Find("body").First().Clone()
	selection.Find("script,style,iframe,noscript,svg,link,meta,nav,aside").Remove()
	selection.Find("img:not([alt]),img[alt='']").Remove()
	selection.Find("[hidden]:not([hidden=until-found])").Remove()
	selection.Find("header,footer").Each(func(_ int, region *goquery.Selection) {
		if region.Closest("article,main,[role=main]").Length() == 0 && region.Find("article,main,[role=main]").Length() == 0 {
			region.Remove()
		}
	})
	selection.Find("form").Each(func(_ int, form *goquery.Selection) {
		if visibleCharacters(form) < boilerplateFormChars {
			form.Remove()
		}
	})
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
