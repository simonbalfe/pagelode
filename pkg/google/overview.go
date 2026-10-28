package google

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

const (
	origin          = "https://www.google.com/"
	titleSuffix     = " - Google Search"
	overviewHeading = "AI Overview"
	repliedHeading  = "AI Mode replied:"
	disclaimer      = "AI responses may include mistakes"
	overviewScope   = `[data-scope-id="turn"]`
)

type Overview struct {
	Found    bool     `json:"found"`
	Markdown string   `json:"markdown,omitempty"`
	Sources  []Source `json:"sources,omitempty"`
}

type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type page struct {
	results  bool
	sorry    bool
	document *goquery.Document
	overview *goquery.Selection
}

func SearchURL(query string, aiOverview bool) string {
	address := origin + "search?hl=en&q=" + url.QueryEscape(query)
	if !aiOverview {
		address += "&udm=14"
	}
	return address
}

func readPage(document fetch.Document) (page, error) {
	parsed, err := goquery.NewDocumentFromReader(strings.NewReader(document.HTML))
	if err != nil {
		return page{}, fmt.Errorf("google: parse results page: %w", err)
	}
	parsed.Find("script, style, noscript").Remove()
	title := strings.TrimSpace(parsed.Find("title").First().Text())
	result := page{
		results:  document.StatusCode == http.StatusOK && strings.HasSuffix(title, titleSuffix),
		sorry:    document.StatusCode == http.StatusTooManyRequests || strings.Contains(document.FinalURL, "/sorry/"),
		document: parsed,
	}
	heading := headingWithText(parsed.Selection, overviewHeading)
	if heading.Length() == 0 {
		return result, nil
	}
	block := heading.Closest(overviewScope)
	if block.Length() == 0 {
		return result, fmt.Errorf("google: AI Overview heading has no %s container", overviewScope)
	}
	fillDeferred(block, deferredFragments(document.HTML))
	block.Find("script, style, noscript").Remove()
	result.overview = block
	return result, nil
}

func readOverview(found page) (Overview, error) {
	if found.overview == nil {
		return Overview{}, nil
	}
	block := found.overview
	result := Overview{Sources: sources(block)}
	dropFrom(block, block.Find("*").FilterFunction(func(_ int, element *goquery.Selection) bool {
		return strings.HasPrefix(strings.TrimSpace(element.Text()), disclaimer)
	}).Last())
	headingWithText(block, overviewHeading).Remove()
	block.Find("h1, h2, h3, h4, h5, h6").FilterFunction(func(_ int, heading *goquery.Selection) bool {
		return strings.TrimSpace(heading.Text()) == repliedHeading
	}).Remove()
	block.Find(`img, svg, [role="button"]`).Remove()
	block.Find("span div").Each(func(_ int, inline *goquery.Selection) {
		for _, node := range inline.Nodes {
			node.Data = "span"
		}
	})
	html, err := goquery.OuterHtml(block)
	if err != nil {
		return Overview{}, fmt.Errorf("google: render AI Overview: %w", err)
	}
	content, err := fetch.ExtractHTML(html, origin, fetch.MarkdownOptions{Mode: fetch.ModeFull})
	if err != nil {
		return Overview{}, fmt.Errorf("google: convert AI Overview: %w", err)
	}
	result.Markdown = strings.TrimSpace(content.Content)
	result.Found = result.Markdown != ""
	if !result.Found {
		result.Sources = nil
	}
	return result, nil
}

func sources(block *goquery.Selection) []Source {
	base, _ := url.Parse(origin)
	var found []Source
	positions := make(map[string]int)
	block.Find("a[aria-label][href]").Each(func(_ int, link *goquery.Selection) {
		title := strings.TrimSpace(link.AttrOr("aria-label", ""))
		href, err := url.Parse(link.AttrOr("href", ""))
		removed := link
		if goquery.NodeName(link.Parent()) == "span" {
			for parent := link.Parent(); goquery.NodeName(parent) == "span"; parent = parent.Parent() {
				removed = parent
			}
		} else if card := link.Closest("li"); card.Length() > 0 {
			removed = card
		}
		removed.Remove()
		if title == "" || err != nil {
			return
		}
		resolved := base.ResolveReference(href)
		if googleOwned(resolved) {
			return
		}
		address := resolved.String()
		position, seen := positions[address]
		switch {
		case !seen:
			positions[address] = len(found)
			found = append(found, Source{Title: title, URL: address})
		case len(title) > len(found[position].Title):
			found[position].Title = title
		}
	})
	return found
}

func googleOwned(link *url.URL) bool {
	return strings.HasSuffix(link.Hostname(), "google.com") && link.Path != "/goto"
}

func headingWithText(scope *goquery.Selection, text string) *goquery.Selection {
	return scope.Find(`[role="heading"]`).FilterFunction(func(_ int, heading *goquery.Selection) bool {
		return strings.TrimSpace(heading.Text()) == text
	}).First()
}

func dropFrom(block *goquery.Selection, marker *goquery.Selection) {
	if marker.Length() == 0 {
		return
	}
	for current := marker; current.Length() > 0 && !current.IsSelection(block); current = current.Parent() {
		current.NextAll().Remove()
	}
	marker.Remove()
}
