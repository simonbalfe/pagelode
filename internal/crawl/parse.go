package crawl

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/abadojack/whatlanggo"
	"golang.org/x/net/html"
)

const maxHTMLBytes = 5 << 20

type parsed struct {
	doc   *goquery.Document
	text  string
	words int
	title string
	h1    string
	lang  string
}

func parse(raw string) parsed {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		doc = goquery.NewDocumentFromNode(&html.Node{Type: html.DocumentNode})
	}
	result := parsed{doc: doc}
	result.title = collapse(doc.Find("title").First().Text())
	result.h1 = collapse(doc.Find("h1").First().Text())
	if lang, ok := doc.Find("html").First().Attr("lang"); ok {
		result.lang = primaryLanguage(lang)
	}
	result.text = visibleText(doc)
	result.words = len(strings.Fields(result.text))
	return result
}

func collapse(value string) string {
	value = strings.ReplaceAll(value, "\u00a0", " ")
	var builder strings.Builder
	builder.Grow(len(value))
	pendingSpace := false
	for index := 0; index < len(value); index++ {
		character := value[index]
		if asciiSpace(character) {
			pendingSpace = true
			continue
		}
		if pendingSpace && builder.Len() > 0 {
			builder.WriteByte(' ')
		}
		pendingSpace = false
		builder.WriteByte(character)
	}
	return strings.TrimSpace(builder.String())
}

func asciiSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n' || character == '\f' || character == '\r'
}

func visibleText(doc *goquery.Document) string {
	body := doc.Find("body").First()
	if body.Length() == 0 {
		body = doc.Selection
	}
	clone := body.Clone()
	clone.Find("script,style,noscript,svg,template,iframe").Remove()
	stripCookieBanners(clone)
	return collapse(textWithSpaces(clone))
}

func textWithSpaces(selection *goquery.Selection) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			builder.WriteString(node.Data)
			builder.WriteByte(' ')
			return
		}
		if node.Type == html.ElementNode && node.Data == "img" {
			writeAlt(&builder, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for _, node := range selection.Nodes {
		walk(node)
	}
	return builder.String()
}

func writeAlt(builder *strings.Builder, image *html.Node) {
	for _, attr := range image.Attr {
		if attr.Key == "alt" && strings.TrimSpace(attr.Val) != "" {
			builder.WriteString(attr.Val)
			builder.WriteByte(' ')
		}
	}
}

func primaryLanguage(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.IndexAny(value, "-_"); index >= 0 {
		value = value[:index]
	}
	return value
}

func detectLanguage(page parsed) string {
	if page.lang != "" {
		return page.lang
	}
	if page.words < 20 {
		return ""
	}
	info := whatlanggo.Detect(page.text)
	if code := info.Lang.Iso6391(); code != "" {
		return code
	}
	return info.Lang.Iso6393()
}

func contentHash(text string) string {
	if text == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.ToLower(text)))
	return hex.EncodeToString(sum[:])
}
