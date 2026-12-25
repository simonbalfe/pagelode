package detect

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	newsroomRule = linkRule{
		name:       "newsroom",
		subdomains: []string{"press", "newsroom"},
		paths: []string{
			"/press", "/newsroom", "/press-releases", "/press-room", "/pressroom", "/press-centre", "/press-center",
			"/media-centre", "/media-center", "/media-coverage", "/in-the-news", "/in-the-press", "/press-coverage", "/news-and-press", "/news-press",
			"/press-and-media", "/press-media",
			"/about/press", "/about/newsroom", "/company/press", "/company/newsroom",
			"/pages/press", "/pages/press-praise", "/presse", "/pressemitteilungen", "/pressespiegel", "/prensa", "/sala-de-prensa", "/espace-presse", "/salle-de-presse",
			"/revue-de-presse", "/communiques-de-presse", "/rassegna-stampa", "/comunicati-stampa", "/napsali-o-nas", "/tiskove-zpravy",
			"/media-room", "/mediaroom", "/media-releases", "/press-release", "/imprensa", "/stampa", "/pers", "/persberichten",
		},
		anchors: words(
			"newsroom", "press room", "press releases", "press centre", "press center", "media centre", "media center", "in the news", "in the press",
			"news & press", "press & news", "news and press", "press and media", "press & media",
			"press & reviews", "press and reviews", "press features", "press & praise", "press coverage", "media coverage", "press kit", "media relations",
			"pressemitteilungen", "pressebereich", "pressespiegel", "espace presse", "salle de presse", "revue de presse", "communiqués de presse", "sala de prensa", "notas de prensa", "rassegna stampa", "comunicati stampa", "area stampa", "persberichten", "pressrum",
			"napsali o nás", "tiskové zprávy",
			"media room", "media releases", "persberichten", "persbericht", "pressmeddelanden", "pressemeldinger", "tiedotteet", "basın", "basın bültenleri", "prasa", "dla mediów", "公司新闻",
			"언론보도", "보도자료", "プレスリリース", "ニュースルーム", "媒体报道", "新闻中心",
		),
		denyAnchor: regexp.MustCompile(`(?i)\b(staff|manager|team|director|editor|careers?|jobs?|contact|writers?|reporters?|authors?|library|catalog|printing|print|pressure|bench|heat|hydraulic|wine|garlic|cider|juice|machines?|equipment)\b`),
	}
	newsPagePress    = regexp.MustCompile(`\b(?:press releases?|news (?:&|and) press|press (?:&|and) news|for immediate release|media (?:coverage|articles|mentions)|in the (?:news|press)|pressemitteilung(?:en)?|communiqués? de presse|notas? de prensa|comunicat[oi] stampa|persbericht(?:en)?|pressmeddelanden?|pressemeldinger?)\b`)
	pressWords       = map[string]bool{"press": true, "presse": true, "prensa": true, "imprensa": true, "stampa": true, "pers": true, "prasa": true, "basın": true}
	newsroomSegments = []string{
		"newsroom", "press-releases", "pressroom", "press-room", "press-centre", "press-center", "press-coverage", "media-coverage",
		"in-the-press", "in-the-news", "news-and-press", "press-and-media", "pressemitteilungen", "pressespiegel", "communiques-de-presse",
		"revue-de-presse", "comunicati-stampa", "rassegna-stampa", "sala-de-prensa", "tiskove-zpravy", "tiskovy-monitoring", "napsali-o-nas",
	}
)

func (inv inventory) newsroom() {
	result := &tally{}
	for _, link := range inv.snapshot.Links {
		confidence, hit, ok := newsroomRule.match(link, inv.domain)
		if !ok {
			hit, ok = inv.newsroomSegment(link)
			confidence = model.ConfidenceMedium
		}
		if !ok && ownLink(link, inv.domain) && !contactLink(link) && pressWords[linkAnchor(link)] {
			hit, ok, confidence = linkHit{kind: "anchor", matched: linkAnchor(link)}, true, model.ConfidenceMedium
		}
		if ok {
			result.add(confidence, model.MethodLink, newsroomRule.proof(link, hit))
		}
	}
	for _, page := range inv.pages {
		if !hasType(page, model.PageNews) {
			continue
		}
		if hit, ok := find(pageText(page), newsPagePress); ok {
			result.add(model.ConfidenceMedium, model.MethodText, hitProof("newsroom.news_page_text", pageURL(page), hit))
		}
	}
	result.set(inv.findings, "has_newsroom")
}

func (inv inventory) newsroomSegment(link model.Link) (linkHit, bool) {
	if !ownLink(link, inv.domain) || contactLink(link) {
		return linkHit{}, false
	}
	for _, segment := range pathSegments(linkURL(link)) {
		name := strings.TrimSuffix(segment, path.Ext(segment))
		if slices.Contains(newsroomSegments, name) {
			return linkHit{kind: "segment", matched: name}, true
		}
	}
	return linkHit{}, false
}
