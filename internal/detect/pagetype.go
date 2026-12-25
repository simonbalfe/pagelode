package detect

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	segmentSplit   = regexp.MustCompile(`[-_.]+`)
	segmentFillers = map[string]bool{"our": true, "us": true, "the": true, "a": true, "an": true, "and": true, "page": true, "all": true, "html": true, "htm": true, "php": true, "aspx": true}
	articleKinds   = []string{"Article", "BlogPosting", "NewsArticle", "TechArticle", "Report", "ScholarlyArticle"}
	pageTitleWords = map[string]*regexp.Regexp{}
)

func init() {
	for pageType, keywords := range links.Keywords {
		pageTitleWords[pageType] = words(keywords...)
	}
}

func (inv inventory) genuinePage(page model.Page, pageType string) bool {
	keywords := links.Keywords[pageType]
	notArticle := !articlePage(page) || pageType == model.PageIntegrations && keywordPage(page, keywords)
	return notArticle && pageLooksLike(page, pageTitleWords[pageType], keywords) && inv.menuSourced(page, keywords)
}

func keywordPage(page model.Page, keywords []string) bool {
	for _, raw := range pageURLs(page) {
		path := urlPath(raw)
		segments := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
		if len(segments) > 0 && !articleFolders[segments[0]] && keywordPath(path, keywords) {
			return true
		}
	}
	return false
}

func pageLooksLike(page model.Page, title *regexp.Regexp, keywords []string) bool {
	if title.MatchString(normalize(page.Title)) || title.MatchString(pageHeading(page)) {
		return true
	}
	for _, raw := range pageURLs(page) {
		if keywordPath(urlPath(raw), keywords) {
			return true
		}
	}
	return false
}

func (inv inventory) menuSourced(page model.Page, keywords []string) bool {
	keys := map[string]bool{}
	for _, raw := range pageURLs(page) {
		keys[urlKey(raw)] = true
	}
	linked := false
	for _, link := range inv.snapshot.Links {
		if !keys[urlKey(linkURL(link))] {
			continue
		}
		linked = true
		if menuLink(link) && keywordPath(linkURLPath(link), keywords) {
			return true
		}
	}
	return !linked && keywordPath(urlPath(page.RequestedURL), keywords)
}

func menuLink(link model.Link) bool {
	return chromeRegion(link) || link.Region == model.RegionSitemap || link.SeenOnPages >= 2
}

func pageURLs(page model.Page) []string {
	var list []string
	for _, raw := range []string{page.RequestedURL, page.FinalURL} {
		if raw != "" {
			list = append(list, raw)
		}
	}
	return list
}

func urlPath(raw string) string {
	return linkURLPath(model.Link{URLNormalized: raw})
}

func keywordPath(path string, keywords []string) bool {
	segments := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	if len(segments) == 0 || len(segments) > 2 {
		return false
	}
	for _, segment := range segments {
		if keywordSegment(segment, keywords) {
			return true
		}
	}
	return false
}

func keywordSegment(segment string, keywords []string) bool {
	tokens := significant(segmentSplit.Split(segment, -1))
	for _, keyword := range keywords {
		want := significant(strings.Fields(keyword))
		if len(want) > 0 && len(tokens) <= len(want)+1 && containsRun(tokens, want) {
			return true
		}
	}
	return false
}

func significant(parts []string) []string {
	var kept []string
	for _, part := range parts {
		if part != "" && !segmentFillers[part] {
			kept = append(kept, part)
		}
	}
	return kept
}

func containsRun(tokens []string, want []string) bool {
	for i := 0; i+len(want) <= len(tokens); i++ {
		if strings.Join(tokens[i:i+len(want)], " ") == strings.Join(want, " ") {
			return true
		}
	}
	return false
}

func articlePage(page model.Page) bool {
	doc := document(page)
	if doc.Find(`meta[property="article:published_time"], meta[property="og:type"][content="article"]`).Length() > 0 {
		return true
	}
	article := false
	doc.Find(`script[type="application/ld+json"]`).EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		var value any
		if json.Unmarshal([]byte(strings.TrimSpace(selection.Text())), &value) == nil {
			article = ldArticle(value)
		}
		return !article
	})
	return article
}

func ldArticle(value any) bool {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			if ldArticle(item) {
				return true
			}
		}
	case map[string]any:
		return ldIs(typed, articleKinds...) || ldArticle(typed["@graph"])
	}
	return false
}
