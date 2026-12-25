package crawl

import (
	"context"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

func (r *run) language(ctx context.Context) {
	home := r.homePage
	language := home.page.Language
	r.site.SiteLanguage = language
	if language == "" || strings.HasPrefix(language, "en") {
		return
	}
	homeNormalized := r.homeNormalized()
	for _, target := range englishCandidates(home.parsed, r.homeURL) {
		if normalized, ok := links.Normalize(target, ""); ok && normalized == homeNormalized {
			continue
		}
		f := r.fetchPage(ctx, target, model.PageHome, true)
		if ctx.Err() != nil {
			return
		}
		candidate := r.buildPage(model.PageHome, target, f)
		if r.englishHome(candidate) {
			r.switchHome(home, candidate)
			return
		}
	}
}

func (r *run) englishHome(candidate built) bool {
	return r.distinctPage(candidate) && strings.HasPrefix(candidate.page.Language, "en")
}

func (r *run) switchHome(original, english built) {
	r.pages[0].PageType = model.PageHomeOriginal
	r.pages[0].PageTypes = []string{model.PageHomeOriginal}
	r.pages = append([]model.Page{english.page}, r.pages...)
	r.site.EnglishURL = english.page.FinalURL
	r.homeURL = english.page.FinalURL
	r.originalHome = &original
	r.homePage = english
}

func englishCandidates(home parsed, homeURL string) []string {
	var english, fallback []string
	home.doc.Find(`link[hreflang][href]`).Each(func(_ int, selection *goquery.Selection) {
		rel, _ := selection.Attr("rel")
		if !slices.Contains(strings.Fields(strings.ToLower(rel)), "alternate") {
			return
		}
		hreflang, _ := selection.Attr("hreflang")
		href, _ := selection.Attr("href")
		resolved, ok := links.Normalize(href, homeURL)
		if !ok {
			return
		}
		switch lang := strings.ToLower(strings.TrimSpace(hreflang)); {
		case strings.HasPrefix(lang, "en"):
			english = append(english, resolved)
		case lang == "x-default":
			fallback = append(fallback, resolved)
		}
	})
	var result []string
	for _, candidate := range append(append(english, fallback...), origin(homeURL)+"/en/") {
		if !slices.Contains(result, candidate) {
			result = append(result, candidate)
		}
	}
	return result
}
