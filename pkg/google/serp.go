package google

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const readMore = "Read more"

type Result struct {
	Position int    `json:"position"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Snippet  string `json:"snippet,omitempty"`
}

func organicResults(found page) []Result {
	base, _ := url.Parse(origin)
	root := found.document.Find("#rso")
	var results []Result
	seen := make(map[string]bool)
	root.Find("a[href] h3").Each(func(_ int, heading *goquery.Selection) {
		link := heading.Closest("a")
		if link.Closest(overviewScope).Length() > 0 {
			return
		}
		href, err := url.Parse(link.AttrOr("href", ""))
		if err != nil {
			return
		}
		resolved := base.ResolveReference(href)
		address := resolved.String()
		if googleOwned(resolved) || seen[address] {
			return
		}
		seen[address] = true
		results = append(results, Result{
			Position: len(results) + 1,
			Title:    collapse(heading.Text()),
			URL:      address,
			Snippet:  snippet(resultBlock(link, root)),
		})
	})
	return results
}

func resultBlock(link *goquery.Selection, root *goquery.Selection) *goquery.Selection {
	block := link
	for parent := link.Parent(); parent.Length() > 0 && !parent.IsSelection(root) && parent.Find("h3").Length() == 1; parent = parent.Parent() {
		block = parent
	}
	return block
}

func snippet(block *goquery.Selection) string {
	longest := ""
	block.Find("[data-sncf]").Each(func(_ int, candidate *goquery.Selection) {
		if text := strings.TrimSpace(strings.TrimSuffix(collapse(candidate.Text()), readMore)); len(text) > len(longest) {
			longest = text
		}
	})
	return longest
}

func collapse(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
