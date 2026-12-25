package crawl

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/links"
)

func metaDescription(doc *goquery.Document) string {
	for _, selector := range []string{`meta[name="description"]`, `meta[name="Description"]`, `meta[property="og:description"]`} {
		if value, ok := doc.Find(selector).First().Attr("content"); ok && strings.TrimSpace(value) != "" {
			return collapse(value)
		}
	}
	return ""
}

func emptyMount(doc *goquery.Document) string {
	found := ""
	doc.Find("#root,#app,#__next").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		clone := selection.Clone()
		clone.Find("script,style,noscript,svg,template").Remove()
		if collapse(clone.Text()) == "" && clone.Find("img,video,canvas,iframe").Length() == 0 {
			id, _ := selection.Attr("id")
			found = "#" + id
			return false
		}
		return true
	})
	return found
}

func noscriptJS(doc *goquery.Document) string {
	text := ""
	doc.Find("noscript").Each(func(_ int, selection *goquery.Selection) {
		text += " " + selection.Text()
	})
	return fetch.NoscriptRequiresJS(text)
}

func thirdPartyHosts(doc *goquery.Document, pageURL, finalDomain string) []string {
	site := links.RegisteredDomain(finalDomain)
	seen := map[string]bool{}
	var hosts []string
	doc.Find("script[src],iframe[src]").Each(func(_ int, selection *goquery.Selection) {
		src, _ := selection.Attr("src")
		normalized, ok := links.Normalize(src, pageURL)
		if !ok {
			return
		}
		host := hostname(normalized)
		if host == "" || seen[host] || links.RegisteredDomain(host) == site {
			return
		}
		seen[host] = true
		hosts = append(hosts, host)
	})
	return hosts
}
