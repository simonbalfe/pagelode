package detect

import (
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
	"golang.org/x/net/html"
)

var (
	documents  sync.Map
	corpora    sync.Map
	techCache  sync.Map
	texts      sync.Map
	assetCache sync.Map
)

func cacheKey(page model.Page) string {
	return page.CrawlID + "\x00" + page.PageID
}

func Forget(crawlID string) {
	prefix := crawlID + "\x00"
	for _, cache := range []*sync.Map{&documents, &techCache, &corpora, &texts, &assetCache} {
		cache.Range(func(key, _ any) bool {
			if strings.HasPrefix(key.(string), prefix) {
				cache.Delete(key)
			}
			return true
		})
	}
}

func document(page model.Page) *goquery.Document {
	key := cacheKey(page)
	if cached, ok := documents.Load(key); ok {
		return cached.(*goquery.Document)
	}
	parsed, err := goquery.NewDocumentFromReader(strings.NewReader(page.HTML))
	if err != nil {
		parsed = goquery.NewDocumentFromNode(&html.Node{Type: html.DocumentNode})
	}
	documents.Store(key, parsed)
	return parsed
}

type pageTextEntry struct {
	text   string
	folded string
}

func pageContent(page model.Page) pageTextEntry {
	key := cacheKey(page)
	if cached, ok := texts.Load(key); ok {
		return cached.(pageTextEntry)
	}
	text := extractPageText(page)
	entry := pageTextEntry{text: text, folded: textmatch.Fold(text)}
	texts.Store(key, entry)
	return entry
}

func pageText(page model.Page) string {
	return pageContent(page).text
}

func foldedPageText(page model.Page) string {
	return pageContent(page).folded
}

func codeCorpus(page model.Page) string {
	key := cacheKey(page)
	if cached, ok := corpora.Load(key); ok {
		return cached.(string)
	}
	var builder strings.Builder
	for _, host := range page.ScriptHosts {
		builder.WriteString("<script src=" + host + "> ")
	}
	for _, node := range document(page).Nodes {
		writeCode(&builder, node)
	}
	if page.RawHTML != "" {
		if raw, err := html.Parse(strings.NewReader(page.RawHTML)); err == nil {
			writeCode(&builder, raw)
		}
	}
	corpus := strings.ToLower(builder.String())
	corpora.Store(key, corpus)
	return corpus
}

func writeCode(builder *strings.Builder, node *html.Node) {
	if node == nil {
		return
	}
	if node.Type == html.ElementNode {
		writeTag(builder, node)
		if node.Data == "script" || node.Data == "style" {
			writeChildText(builder, node)
			return
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeCode(builder, child)
	}
}

func writeTag(builder *strings.Builder, node *html.Node) {
	builder.WriteString("<" + node.Data)
	for _, attr := range node.Attr {
		builder.WriteString(" " + attr.Key + "=\"" + attr.Val + "\"")
	}
	builder.WriteString("> ")
}

func writeChildText(builder *strings.Builder, node *html.Node) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.TextNode {
			builder.WriteString(child.Data + " ")
		}
	}
}
