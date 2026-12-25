package crawl

import (
	"context"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/links"
)

func (r *run) resources(ctx context.Context) {
	base := origin(r.homeURL)
	r.robots = r.textFile(ctx, base+"/robots.txt")
	r.llms = r.textFile(ctx, base+"/llms.txt")
	if feed := r.feedURL(); feed != "" {
		r.rss = r.textFile(ctx, feed)
	}
	if !r.crawler.options.SitemapLazy {
		r.sitemaps(ctx)
	}
}

func (r *run) textFile(ctx context.Context, target string) string {
	if body, ok := r.textResource(ctx, target); ok && !looksLikeHTML(body) {
		return body
	}
	return ""
}

func (r *run) textResource(ctx context.Context, target string) (string, bool) {
	f := r.plain(ctx, target, true)
	if !f.ok() || f.doc.StatusCode != 200 {
		return "", false
	}
	if f.doc.Type == fetch.ContentText {
		return f.doc.Text, true
	}
	return f.doc.HTML, f.doc.Type == fetch.ContentHTML
}

func (r *run) feedURL() string {
	if r.homePage.parsed.doc == nil {
		return ""
	}
	feed := ""
	r.homePage.parsed.doc.Find(`link[rel~="alternate"]`).EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		kind := strings.ToLower(strings.TrimSpace(selection.AttrOr("type", "")))
		if kind != "application/rss+xml" && kind != "application/atom+xml" {
			return true
		}
		if normalized, ok := links.Normalize(selection.AttrOr("href", ""), r.homeURL); ok {
			feed = normalized
			return false
		}
		return true
	})
	return feed
}

func looksLikeHTML(body string) bool {
	trimmed := strings.TrimLeft(body, " \t\r\n")
	if len(trimmed) > 512 {
		trimmed = trimmed[:512]
	}
	head := asciiLower(trimmed)
	return strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html") || strings.Contains(head, "<head")
}
