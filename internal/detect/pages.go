package detect

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/model"
)

var softNotFound = regexp.MustCompile(`(?i)\b404\b|not found|page (cannot|can't|could not|couldn't) be found|(doesn't|does not|no longer) exist`)

func pageURL(page model.Page) string {
	if page.FinalURL != "" {
		return page.FinalURL
	}
	return page.RequestedURL
}

func fetched(page model.Page) bool {
	return page.Error == "" && page.HTTPStatus >= 200 && page.HTTPStatus < 300
}

func pageOK(page model.Page) bool {
	return fetched(page) && page.HTML != ""
}

func notFoundPage(page model.Page) bool {
	return softNotFound.MatchString(page.Title) || softNotFound.MatchString(pageHeading(page))
}

func pageHeading(page model.Page) string {
	return elementText(document(page).Find("h1").First())
}

func hasType(page model.Page, pageType string) bool {
	if page.PageType == pageType {
		return true
	}
	for _, other := range page.PageTypes {
		if other == pageType {
			return true
		}
	}
	return false
}

func hasAnyType(page model.Page, types []string) bool {
	for _, pageType := range types {
		if hasType(page, pageType) {
			return true
		}
	}
	return false
}

func fetchedPages(snapshot model.Snapshot) []model.Page {
	var pages []model.Page
	for _, page := range snapshot.Pages {
		if page.HTML == "" || page.Error != "" {
			continue
		}
		pages = append(pages, page)
	}
	return pages
}

func sitePages(snapshot model.Snapshot, types ...string) []model.Page {
	seen := map[string]bool{}
	var pages []model.Page
	for _, page := range snapshot.Pages {
		if !fetched(page) || !hasAnyType(page, types) {
			continue
		}
		key := page.PageID + "\x00" + pageURL(page)
		if seen[key] {
			continue
		}
		seen[key] = true
		pages = append(pages, page)
	}
	return pages
}

func contentPages(snapshot model.Snapshot) []model.Page {
	var pages []model.Page
	for _, page := range sitePages(snapshot, append([]string{model.PageHome}, model.PageTypes...)...) {
		if page.PageType != model.PageTeam {
			pages = append(pages, page)
		}
	}
	return pages
}

func attemptedPages(snapshot model.Snapshot, types ...string) bool {
	for _, page := range snapshot.Pages {
		if hasAnyType(page, types) {
			return true
		}
	}
	return false
}
