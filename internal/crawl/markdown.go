package crawl

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"golang.org/x/net/html"
)

var imageToken = regexp.MustCompile(`QEIMGALT(\d+)QE`)

func markdown(parsedDoc *goquery.Document, baseURL string) string {
	doc := goquery.CloneDocument(parsedDoc)
	stripCookieBanners(doc.Selection)
	alts := replaceImageAlts(doc)
	headerText := regionText(doc, "header,[role=banner],nav,[role=navigation]", "footer,[role=contentinfo],main,[role=main],article")
	footerText := regionText(doc, "footer,[role=contentinfo]", "main,[role=main],article")
	serialized, err := doc.Html()
	if err != nil {
		return ""
	}
	var builder strings.Builder
	builder.WriteString(strings.TrimSpace(restoreImages(mainContent(serialized, baseURL), alts)))
	writeSection(&builder, "Header", headerText, alts)
	writeSection(&builder, "Footer", footerText, alts)
	return strings.TrimSpace(builder.String())
}

func replaceImageAlts(doc *goquery.Document) []string {
	alts := []string{}
	doc.Find("img[alt]").Each(func(_ int, selection *goquery.Selection) {
		alt, _ := selection.Attr("alt")
		alt = collapse(alt)
		if alt == "" {
			return
		}
		if len(selection.Nodes) > 0 {
			node := selection.Nodes[0]
			node.Type = html.TextNode
			node.DataAtom = 0
			node.Data = fmt.Sprintf(" QEIMGALT%dQE ", len(alts))
			node.Attr = nil
			node.FirstChild = nil
			node.LastChild = nil
		}
		alts = append(alts, alt)
	})
	return alts
}

func mainContent(serialized, baseURL string) string {
	if extracted, err := fetch.ExtractHTML(serialized, baseURL, fetch.ModeAuto); err == nil {
		return extracted.Content
	}
	return ""
}

func restoreImages(value string, alts []string) string {
	return imageToken.ReplaceAllStringFunc(value, func(token string) string {
		var index int
		if _, err := fmt.Sscanf(imageToken.FindStringSubmatch(token)[1], "%d", &index); err != nil || index >= len(alts) {
			return ""
		}
		return "[img: " + alts[index] + "]"
	})
}

func writeSection(builder *strings.Builder, name, text string, alts []string) {
	if text == "" {
		return
	}
	builder.WriteString("\n\n## " + name + "\n\n")
	builder.WriteString(restoreImages(text, alts))
}

func regionText(doc *goquery.Document, selector, excluded string) string {
	var pieces []string
	seen := map[string]bool{}
	doc.Find(selector).Each(func(_ int, selection *goquery.Selection) {
		if selection.ParentsFiltered(selector).Length() > 0 || selection.ParentsFiltered(excluded).Length() > 0 {
			return
		}
		clone := selection.Clone()
		clone.Find("script,style,noscript,svg,template,iframe").Remove()
		for _, node := range clone.Nodes {
			pieces = appendTextPieces(pieces, seen, node)
		}
	})
	return strings.Join(pieces, " | ")
}

func appendTextPieces(pieces []string, seen map[string]bool, node *html.Node) []string {
	if node.Type == html.TextNode {
		piece := collapse(node.Data)
		if piece != "" && !seen[piece] {
			seen[piece] = true
			pieces = append(pieces, piece)
		}
		return pieces
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		pieces = appendTextPieces(pieces, seen, child)
	}
	return pieces
}
