package fetch

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
	maximumLinks             = 100
	maximumStructuredChars   = 2_500
	imageTokenFormat         = " PAGELODEIMG%dALT "
	headerSelector           = "header,[role=banner],nav,[role=navigation]"
	headerExcluded           = "footer,[role=contentinfo],main,[role=main],article"
	footerSelector           = "footer,[role=contentinfo]"
	footerExcluded           = "main,[role=main],article"
	formWrapperShare         = 0.5
	maximumContactLabel      = 240
	minimumContactLabel      = 40
	contactsHeading          = "## Contacts outside the main content"
)

var (
	phonePattern   = regexp.MustCompile(`\(?\b[2-9]\d{2}\)?[\s.\-]?\d{3}[\s.\-]?\d{4}\b`)
	emailPattern   = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	finalsiteEmail = regexp.MustCompile(`insertEmail\(\s*"([A-Za-z0-9_\-]+)"\s*,\s*"([^"]+)"\s*,\s*"([^"]+)"`)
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
	decodeProtectedEmails(document)
	source := document.Find("body").First().Clone()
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
	if options.Mode != ModeArticle {
		if contacts := missingContacts(source, content+"\n\n"+chrome); contacts != "" {
			content += "\n\n" + contacts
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
		if len(image.Nodes) > 0 {
			node := image.Nodes[0]
			node.Type = html.TextNode
			node.DataAtom = 0
			node.Data = fmt.Sprintf(imageTokenFormat, len(alts))
			node.Attr = nil
			node.FirstChild = nil
			node.LastChild = nil
		}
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
		if node == nil {
			return
		}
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
	bodyCharacters := visibleCharacters(selection)
	selection.Find("form").Each(func(_ int, form *goquery.Selection) {
		if float64(visibleCharacters(form)) < formWrapperShare*float64(bodyCharacters) {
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

func decodeProtectedEmails(document *goquery.Document) {
	for _, match := range finalsiteEmail.FindAllStringSubmatch(document.Find("script:not([src])").Text(), -1) {
		address := reversed(match[3]) + "@" + reversed(match[2])
		target := document.Find("#" + match[1])
		if target.Length() == 0 || !emailPattern.MatchString(address) {
			continue
		}
		target.SetHtml(`<a></a>`)
		target.Find("a").SetAttr("href", "mailto:"+address).SetText(address)
	}
	document.Find("[data-cfemail]").Each(func(_ int, element *goquery.Selection) {
		encoded, _ := element.Attr("data-cfemail")
		if address, ok := cloudflareEmail(encoded); ok {
			element.SetText(address)
			element.RemoveAttr("data-cfemail")
		}
	})
	document.Find(`a[href*="/cdn-cgi/l/email-protection"]`).Each(func(_ int, link *goquery.Selection) {
		href, _ := link.Attr("href")
		_, encoded, found := strings.Cut(href, "#")
		address, ok := cloudflareEmail(encoded)
		if !found || !ok {
			return
		}
		link.SetAttr("href", "mailto:"+address)
		if !strings.Contains(link.Text(), address) {
			link.SetText(address)
		}
	})
}

func reversed(value string) string {
	runes := []rune(value)
	for left, right := 0, len(runes)-1; left < right; left, right = left+1, right-1 {
		runes[left], runes[right] = runes[right], runes[left]
	}
	return string(runes)
}

func cloudflareEmail(encoded string) (string, bool) {
	raw, err := hex.DecodeString(encoded)
	if err != nil || len(raw) < 2 {
		return "", false
	}
	decoded := make([]byte, len(raw)-1)
	for index, value := range raw[1:] {
		decoded[index] = value ^ raw[0]
	}
	address := html.UnescapeString(string(decoded))
	return address, utf8.ValidString(address) && emailPattern.MatchString(address) && !strings.ContainsAny(address, " <>\"")
}

func missingContacts(source *goquery.Selection, content string) string {
	root := source.Clone()
	root.Find("script,style,noscript,svg,template,[hidden]").Remove()
	present := contactKeys(content)
	labels := make(map[string]int)
	lines := make([]string, 0)
	add := func(key string, label string, value string) {
		if _, ok := present[key]; ok || key == "" || label == "" {
			return
		}
		present[key] = struct{}{}
		index, ok := labels[label]
		if !ok {
			index = len(lines)
			labels[label] = index
			lines = append(lines, label)
		}
		if value != "" && !strings.Contains(lines[index], value) {
			lines[index] += " " + value
		}
	}
	root.Find(`a[href^="tel:"],a[href^="mailto:"],a[href^="TEL:"],a[href^="MAILTO:"]`).Each(func(_ int, link *goquery.Selection) {
		href, _ := link.Attr("href")
		scheme, value, _ := strings.Cut(href, ":")
		value, _, _ = strings.Cut(value, "?")
		if unescaped, err := url.PathUnescape(value); err == nil {
			value = unescaped
		}
		value = strings.TrimSpace(value)
		key := strings.ToLower(value)
		if strings.EqualFold(scheme, "tel") {
			key = phoneKey(value)
		}
		add(key, contactLabel(link), value)
	})
	root.Find("*").Each(func(_ int, element *goquery.Selection) {
		var own strings.Builder
		element.Contents().Each(func(_ int, child *goquery.Selection) {
			if goquery.NodeName(child) == "#text" {
				own.WriteString(child.Text())
				own.WriteByte(' ')
			}
		})
		text := own.String()
		for _, match := range phonePattern.FindAllString(text, -1) {
			add(phoneKey(match), contactLabel(element), "")
		}
		for _, match := range emailPattern.FindAllString(text, -1) {
			add(strings.ToLower(match), contactLabel(element), "")
		}
	})
	if len(lines) == 0 {
		return ""
	}
	return contactsHeading + "\n\n- " + strings.Join(lines, "\n- ")
}

func spacedText(selection *goquery.Selection) string {
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node == nil {
			return
		}
		switch node.Type {
		case html.TextNode:
			text.WriteString(node.Data)
		case html.ElementNode:
			text.WriteByte(' ')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
		if node.Type == html.ElementNode {
			text.WriteByte(' ')
		}
	}
	for _, node := range selection.Nodes {
		walk(node)
	}
	return normalized(text.String())
}

func contactKeys(text string) map[string]struct{} {
	keys := make(map[string]struct{})
	for _, match := range phonePattern.FindAllString(text, -1) {
		keys[phoneKey(match)] = struct{}{}
	}
	for _, match := range emailPattern.FindAllString(text, -1) {
		keys[strings.ToLower(match)] = struct{}{}
	}
	return keys
}

func phoneKey(value string) string {
	digits := make([]byte, 0, 16)
	for index := range len(value) {
		if value[index] >= '0' && value[index] <= '9' {
			digits = append(digits, value[index])
		}
	}
	if len(digits) == 11 && digits[0] == '1' {
		digits = digits[1:]
	}
	if len(digits) < 10 {
		return ""
	}
	return string(digits[:10])
}

func contactLabel(element *goquery.Selection) string {
	const blocks = "address,p,li,tr,dd,dt,td,th,h1,h2,h3,h4,h5,h6,div,section"
	label := ""
	for block := element.Closest(blocks); block.Length() > 0; block = block.Parent().Closest(blocks) {
		text := spacedText(block)
		if utf8.RuneCountInString(text) > maximumContactLabel {
			break
		}
		label = text
		if utf8.RuneCountInString(text) >= minimumContactLabel {
			break
		}
	}
	if label == "" {
		own := []rune(spacedText(element))
		if len(own) > maximumContactLabel {
			own = own[:maximumContactLabel]
		}
		label = string(own)
	}
	if utf8.RuneCountInString(label) < minimumContactLabel {
		if heading := nearestHeading(element); heading != "" && !strings.Contains(label, heading) {
			return heading + ": " + label
		}
	}
	return label
}

func nearestHeading(element *goquery.Selection) string {
	const headings = "h1,h2,h3,h4,h5,h6,strong,b"
	for node, level := element, 0; node.Length() > 0 && level < 8; node, level = node.Parent(), level+1 {
		heading := ""
		node.PrevAll().EachWithBreak(func(_ int, sibling *goquery.Selection) bool {
			if sibling.Is(headings) {
				heading = spacedText(sibling)
			} else if inner := sibling.Find(headings).Last(); inner.Length() > 0 {
				heading = spacedText(inner)
			}
			return heading == ""
		})
		if heading != "" && utf8.RuneCountInString(heading) <= maximumContactLabel {
			return heading
		}
	}
	return ""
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
		for _, key := range []string{"@graph", "contactPoint", "employee", "member", "department", "subOrganization"} {
			if nested, ok := typed[key]; ok {
				collectStructured(nested, lines)
			}
		}
		renderStructuredNode(typed, lines)
		if facts := compactFacts(typed, []string{"name", "jobTitle", "contactType", "telephone", "email", "faxNumber"}); scalar(typed["telephone"]) != "" || scalar(typed["email"]) != "" {
			lines["Contact: "+strings.Join(facts, "; ")] = struct{}{}
		}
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
