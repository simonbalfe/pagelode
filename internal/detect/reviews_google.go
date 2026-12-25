package detect

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

const attrGoogleReviews = "has_google_reviews"

var (
	googleReviewWidgets = []vendorNeedles{
		{"SociableKit", []string{"sociablekit.com/google-reviews", "sk-ww-google-reviews"}},
		{"Trustindex", []string{"wp-reviews-plugin-for-google", "trustindex.io/assets/platform/google"}},
		{"Widget for Google Reviews", []string{"widget-google-reviews"}},
		{"Google Places Reviews", []string{"google-places-reviews", "wp-google-places-review-slider"}},
		{"Elfsight", []string{"eapps-google-reviews", "elfsight.com/google-reviews-widget"}},
		{"Featurable", []string{"featurable.com"}},
		{"Reviews On My Website", []string{"reviewsonmywebsite.com"}},
	}
	googleReviewWidgetKinds = []string{"script", "iframe", "img", "class", "source"}
	googleReviewLinks       = []string{"search.google.com/local/writereview", "search.google.com/local/reviews"}
	googleReviewHref        = regexp.MustCompile(`\bgoogle\.[a-z.]+/maps/contrib/|\bgoogle\.[a-z.]+/search\?[^"' ]*reviews?\b`)
	googleReviewText        = gated(`\bgoogle[\s-]?(?:reviews?|bewertungen|rezensionen|recensies|recensioner|anmeldelser|arvostelut|yorumlar\pL*|recenzje)\b|\b(?:avis|recensioni|avaliações|avaliacoes|reseñas|opiniones|bewertungen|rezensionen|reviews?|omdömen|anmeldelser|opinie|recenzje|beoordelingen)\s+(?:\pL+\s+){0,2}?(?:on|op|auf|bei|sur|su|no|na|en|de|på|w|in|from|via|di)?\s*google\b|\bsource of the review is google\b|\brated\s+[1-5](?:[.,]\d)?\s*(?:★|⭐|stars?|/\s*5)?\s+on\s+google\b|\b[1-5][.,]\d\s*(?:★|⭐|stars?|/\s*5)?\s+on\s+google\b|\bgoogle\s+[1-5][.,]\d\s*(?:★|⭐|stars?|/\s*5)`)
	googleReviewService     = regexp.MustCompile(`(?i)google\s+reviews?\s+(?:manag|generat|growth|automat|software|marketing|services?|tools?|strateg|optimi[sz]|per\s+location)|(?:manag\pL*|automat\pL*|generat\pL*|get|grow|boost|more)\s+(?:your\s+|more\s+)?google\s+reviews?|review\s+(?:management|generation)|google\s+business\s+profile`)
	googleReviewSkipPath    = regexp.MustCompile(`^/(?:blog|blogs|news|insights|articles?|posts?|journal)(?:/|$)|privacy|polic|terms|legal|cookie`)
)

func detectGoogleReviews(page model.Page, list []asset, findings *Findings) {
	pageAddress := pageURL(page)
	for _, vendor := range googleReviewWidgets {
		if item, ok := matchReviewAsset(list, googleReviewWidgetKinds, vendor.Needles...); ok {
			setTrue(findings, attrGoogleReviews, model.ConfidenceHigh, model.MethodCode, proof("google_reviews.widget_asset", pageAddress, vendor.Name+": "+item.Value, item.Value))
			return
		}
	}
	if !googleReviewSkipPath.MatchString(urlPath(pageAddress)) {
		if hit, ok := findFolded(pageText(page), foldedPageText(page), googleReviewText); ok && !googleReviewService.MatchString(hit.snippet) {
			setTrue(findings, attrGoogleReviews, model.ConfidenceMedium, model.MethodText, hitProof("google_reviews.text", pageAddress, hit))
		}
	}
	document(page).Find("a[href]").EachWithBreak(func(_ int, anchor *goquery.Selection) bool {
		href := lowerAttr(anchor, "href")
		if !googleReviewLink(href) {
			return true
		}
		label := normalize(anchor.Text() + " " + anchor.AttrOr("aria-label", ""))
		setTrue(findings, attrGoogleReviews, model.ConfidenceMedium, model.MethodLink, proof("google_reviews.review_link", pageAddress, "Google review link: "+href+" ("+label+")", href))
		return false
	})
}

func googleReviewLink(href string) bool {
	for _, needle := range googleReviewLinks {
		if strings.Contains(href, needle) {
			return true
		}
	}
	return strings.Contains(href, "g.page/r/") && strings.Contains(href, "/review") || googleReviewHref.MatchString(href)
}
