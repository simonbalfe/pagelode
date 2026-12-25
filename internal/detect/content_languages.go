package detect

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

func detectSiteLanguages(snapshot model.Snapshot, findings *Findings) {
	var languages listTally
	for _, page := range sitePages(snapshot, model.PageHome) {
		url := pageURL(page)
		doc := document(page)
		if raw := doc.Find("html").AttrOr("lang", ""); languageCode(raw) != "" {
			languages.add(languageCode(raw), model.ConfidenceHigh, model.MethodCode, proof("site_languages.html_lang", url, `<html lang="`+raw+`">`, raw))
		}
		doc.Find(`link[rel~="alternate"][hreflang]`).Each(func(_ int, selection *goquery.Selection) {
			raw := selection.AttrOr("hreflang", "")
			if code := languageCode(raw); code != "" {
				languages.add(code, model.ConfidenceHigh, model.MethodCode, proof("site_languages.hreflang", url, `hreflang="`+raw+`" `+selection.AttrOr("href", ""), raw))
			}
		})
	}
	if code := languageCode(snapshot.Site.SiteLanguage); code != "" {
		languages.add(code, model.ConfidenceHigh, model.MethodCode, proof("site_languages.detected_language", snapshot.Site.FinalURL, "home page language: "+snapshot.Site.SiteLanguage, snapshot.Site.SiteLanguage))
	}
	languages.set(findings, "site_languages")
}

func languageCode(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(tag, "_", "-")))
	primary, _, _ := strings.Cut(tag, "-")
	if len(primary) < 2 || len(primary) > 3 {
		return ""
	}
	for _, letter := range primary {
		if letter < 'a' || letter > 'z' {
			return ""
		}
	}
	return primary
}
