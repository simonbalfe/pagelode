package llm

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxCaseTitles  = 20
	maxTitleLength = 160
	minTitleLength = 8
)

var genericTitle = regexp.MustCompile(`(?i)^(read|learn|see|view|load|explore|discover|watch|download|show|get|contact|book|request|start|try)\b|^(case stud(y|ies)|customer stories|customers|success stories|testimonials|resources)$`)

func pageURL(page model.Page) string {
	if page.FinalURL != "" {
		return page.FinalURL
	}
	return page.RequestedURL
}

func usable(page model.Page) bool {
	return page.Error == "" && strings.TrimSpace(page.Markdown) != ""
}

func pagesOf(snapshot model.Snapshot, pageType string, limit int) []model.Page {
	var pages []model.Page
	for _, page := range snapshot.PagesOfType(pageType) {
		if !usable(page) {
			continue
		}
		pages = append(pages, page)
		if limit > 0 && len(pages) == limit {
			break
		}
	}
	return pages
}

func homePage(snapshot model.Snapshot) (model.Page, bool) {
	pages := pagesOf(snapshot, model.PageHome, 1)
	if len(pages) == 0 {
		return model.Page{}, false
	}
	return pages[0], true
}

type titleList struct {
	titles []string
	seen   map[string]bool
}

func (l *titleList) add(raw string) {
	title := collapse(raw)
	key := strings.ToLower(title)
	if len(l.titles) >= maxCaseTitles || l.seen[key] || utf8.RuneCountInString(title) < minTitleLength || genericTitle.MatchString(title) {
		return
	}
	l.seen[key] = true
	l.titles = append(l.titles, truncate(title, maxTitleLength))
}

func caseStudyTitles(snapshot model.Snapshot) []string {
	list := titleList{seen: map[string]bool{}}
	sources := map[string]bool{}
	for _, page := range pagesOf(snapshot, model.PageCaseStudies, 0) {
		sources[page.RequestedURL] = true
		sources[pageURL(page)] = true
		headingTitles(page, &list)
	}
	for _, link := range snapshot.Links {
		if link.SourcePageType == model.PageCaseStudies && link.Region == model.RegionBody && link.IsInternal && sources[link.SourceURL] {
			list.add(link.AnchorText)
		}
	}
	return list.titles
}

func headingTitles(page model.Page, list *titleList) {
	if page.HTML == "" {
		return
	}
	document, err := goquery.NewDocumentFromReader(strings.NewReader(page.HTML))
	if err != nil {
		return
	}
	document.Find("h2, h3, h4").Each(func(_ int, heading *goquery.Selection) {
		if heading.Closest("header, nav, footer").Length() == 0 {
			list.add(heading.Text())
		}
	})
}
