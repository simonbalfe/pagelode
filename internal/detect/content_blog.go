package detect

import (
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	blogRule = linkRule{
		name:       "blog",
		subdomains: []string{"blog"},
		paths:      []string{"/blog", "/blogs", "/insights", "/articles", "/resources/blog"},
		anchors:    words("blog", "insights", "articles"),
	}
	blogExternal = regexp.MustCompile(`\bmedium\.com/@|\.substack\.com\b`)

	blogRootPath     = regexp.MustCompile(`^/(blog|blogs|news|insights|articles|posts|journal|resources/blog)(?:-[^/]*)?(?:/|$)`)
	blogTaxonomyPath = regexp.MustCompile(`/(category|categories|tag|tags|author|authors|autor|autore|auteur|kategoria|categoria|topic|topics|page|feed)(/|$)`)
	datedPostPath    = regexp.MustCompile(`^(?:/[^/]+)?/(?:19|20)\d{2}/\d{1,2}/[^/]+`)
	postSitemapName  = regexp.MustCompile(`post|blog|news|article`)
	nonPostFeed      = regexp.MustCompile(`/comments/feed\b|/feed/comments\b|/collections/|/products(\.atom|\.rss|\.xml|/|$)`)
	placeholderFeed  = regexp.MustCompile(`(?i)<title[^>]*>\s*(?:<!\[CDATA\[)?\s*(?:hello world!?|post \d+ headline|blog post title|sample post\b|example post\b|lorem ipsum|(?:minimal|standard) post with|welcome to the gutenberg editor)`)
)

func (inv inventory) blog() {
	result := tally{}
	posts := inv.hasBlogPosts()
	for _, link := range inv.snapshot.Links {
		if link.Region == model.RegionSitemap && !posts {
			continue
		}
		inv.blogLink(link, &result)
	}
	inv.blogFeeds(&result)
	result.set(inv.findings, "has_blog")
	if result.found() {
		inv.blogLastPost()
	}
}

func (inv inventory) hasBlogPosts() bool {
	for _, link := range inv.snapshot.Links {
		if inv.blogPostLink(link) {
			return true
		}
	}
	return false
}

func (inv inventory) blogLink(link model.Link, result *tally) {
	if confidence, hit, ok := blogRule.match(link, inv.domain); ok {
		result.add(confidence, model.MethodLink, blogRule.proof(link, hit))
		return
	}
	if external := blogExternal.FindString(strings.ToLower(linkURL(link))); external != "" && chromeRegion(link) {
		result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "blog.external_menu_link", external))
		return
	}
	if ownLink(link, inv.domain) && pathUnder(linkURLPath(link), "/news") {
		result.add(model.ConfidenceMedium, model.MethodLink, linkProof(link, "blog.news_path", "/news"))
	}
}

type feedLink struct {
	page model.Page
	href string
	url  string
}

func (inv inventory) blogFeeds(result *tally) {
	feeds := inv.feedLinks()
	if len(feeds) == 0 || placeholderFeed.MatchString(inv.snapshot.RSS) {
		return
	}
	posts := !nonPostFeed.MatchString(strings.ToLower(fetchedFeed(feeds).url))
	if !(posts && datedItems(inv.snapshot.RSS) >= 2) && !inv.menuBlogLink() {
		return
	}
	for _, feed := range feeds {
		if !nonPostFeed.MatchString(strings.ToLower(feed.url)) {
			result.add(model.ConfidenceHigh, model.MethodCode, proof("blog.feed_dated_items", pageURL(feed.page), feed.href, feed.href))
		}
	}
}

func fetchedFeed(feeds []feedLink) feedLink {
	for _, feed := range feeds {
		if feed.page.PageType == model.PageHome {
			return feed
		}
	}
	return feeds[0]
}

func (inv inventory) feedLinks() []feedLink {
	var feeds []feedLink
	for _, page := range inv.pages {
		document(page).Find(`link[rel~="alternate"]`).Each(func(_ int, selection *goquery.Selection) {
			kind := strings.ToLower(selection.AttrOr("type", ""))
			if kind != "application/rss+xml" && kind != "application/atom+xml" {
				return
			}
			href := selection.AttrOr("href", kind)
			feeds = append(feeds, feedLink{page: page, href: href, url: resolveURL(pageURL(page), href)})
		})
	}
	return feeds
}

func (inv inventory) menuBlogLink() bool {
	for _, link := range inv.snapshot.Links {
		if _, _, ok := blogRule.match(link, inv.domain); ok && chromeRegion(link) {
			return true
		}
	}
	return false
}

func datedItems(feed string) int {
	count := 0
	for _, raw := range feedDates(feed) {
		if _, ok := parseDate(raw); ok {
			count++
		}
	}
	return count
}

func (inv inventory) blogLastPost() {
	var latest latestUpdate
	confidence := model.ConfidenceHigh
	inv.feedPostDates(&latest)
	if latest.at.IsZero() {
		confidence = model.ConfidenceMedium
		inv.sitemapPostDates(&latest)
	}
	if latest.at.IsZero() {
		return
	}
	inv.findings.Set(Finding{Attribute: "blog_last_post_date", Value: latest.at.UTC().Format(updateDateLayout), Confidence: confidence, Method: model.MethodCode, Evidence: []model.Proof{latest.proof}})
}

func (inv inventory) feedPostDates(latest *latestUpdate) {
	feeds := inv.feedLinks()
	if len(feeds) == 0 {
		return
	}
	fetched := fetchedFeed(feeds)
	if nonPostFeed.MatchString(strings.ToLower(fetched.url)) {
		return
	}
	reference := newestFetch(inv.pages)
	for _, raw := range feedPublishDates(inv.snapshot.RSS) {
		if at, ok := parseDate(raw); ok {
			latest.consider(at, reference, proof("blog.feed_post_date", fetched.url, "feed item date: "+raw, raw))
		}
	}
}

func (inv inventory) sitemapPostDates(latest *latestUpdate) {
	dated, shared := datedSitemapLinks(inv.snapshot.Links, inv.blogPostLink)
	for _, link := range dated {
		count := shared[link.Lastmod.Unix()]
		if bulkStamp(count, len(dated)) || generatedStamp(*link.Lastmod, link.DiscoveredAt, count, len(dated)) {
			continue
		}
		latest.consider(*link.Lastmod, link.DiscoveredAt, linkProof(link, "blog.sitemap_lastmod", link.Lastmod.UTC().Format(time.RFC3339)))
	}
}

func (inv inventory) blogPostLink(link model.Link) bool {
	if !ownLink(link, inv.domain) {
		return false
	}
	linkPath := linkURLPath(link)
	if blogTaxonomyPath.MatchString(linkPath) {
		return false
	}
	if subdomainLabel(linkHost(link), inv.domain) == "blog" {
		return linkPath != ""
	}
	if datedPostPath.MatchString(linkPath) {
		return true
	}
	rest, underRoot := blogPathRest(linkPath)
	if underRoot {
		return rest != ""
	}
	return linkPath != "" && postSitemapName.MatchString(sitemapFileName(link))
}

func blogPathRest(linkPath string) (string, bool) {
	root := blogRootPath.FindStringSubmatch(linkPath)
	if root == nil {
		return "", false
	}
	rest := strings.Trim(linkPath[len(root[0]):], "/")
	if root[1] == "blogs" {
		_, rest, _ = strings.Cut(rest, "/")
	}
	return rest, true
}

func sitemapFileName(link model.Link) string {
	parsed, err := url.Parse(link.SourceURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Path[strings.LastIndex(parsed.Path, "/")+1:])
}

func bulkStamp(shared int, total int) bool {
	return total >= 3 && shared >= 3 && shared*2 > total
}
