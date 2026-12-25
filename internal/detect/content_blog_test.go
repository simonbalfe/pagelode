package detect

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	oneItemFeed  = `<rss><channel><item><pubDate>Tue, 03 Feb 2026 10:00:00 +0000</pubDate></item></channel></rss>`
	twoItemsFeed = `<rss><channel><item><pubDate>Tue, 03 Feb 2026 10:00:00 +0000</pubDate></item><item><pubDate>Wed, 04 Mar 2026 10:00:00 GMT</pubDate></item></channel></rss>`
)

func blogFindings(t *testing.T, feeds string, rss string, links []model.Link) *Findings {
	page := testPage(t, "home", model.PageHome, "https://example.com/", "Example", "<p>home</p>")
	page.HTML = "<html><head>" + feeds + "</head><body><p>home</p></body></html>"
	snapshot := model.Snapshot{Site: model.Site{CrawlID: t.Name(), FinalURL: "https://example.com/"}, Pages: []model.Page{page}, Links: links, RSS: rss}
	findings := NewFindings()
	newInventory(snapshot, findings).blog()
	return findings
}

func feedTag(href string) string {
	return `<link rel="alternate" type="application/rss+xml" href="` + href + `">`
}

func TestBlogWordPressDefaultFeedIgnored(t *testing.T) {
	findings := blogFindings(t, feedTag("https://example.com/feed/")+feedTag("https://example.com/comments/feed/"), oneItemFeed, nil)
	if findings.True("has_blog") {
		t.Fatal("WordPress default feed counted as blog")
	}
}

func TestBlogShopCollectionFeedIgnored(t *testing.T) {
	atom := `<link rel="alternate" type="application/atom+xml" href="/collections/all.atom">`
	if blogFindings(t, atom, twoItemsFeed, nil).True("has_blog") {
		t.Fatal("collection atom feed counted as blog")
	}
}

func TestBlogFeedWithDatedPosts(t *testing.T) {
	findings := blogFindings(t, feedTag("https://example.com/feed/"), twoItemsFeed, nil)
	if !findings.True("has_blog") {
		t.Fatal("feed with dated posts not counted")
	}
}

func TestBlogFeedWithMenuLink(t *testing.T) {
	links := []model.Link{testLink("https://example.com/blog", model.RegionNav, "Blog")}
	findings := blogFindings(t, feedTag("https://example.com/feed/"), "", links)
	finding, _ := findings.Get("has_blog")
	if finding.Method != model.MethodCode {
		t.Fatalf("feed not counted alongside nav blog link: %+v", finding)
	}
}
