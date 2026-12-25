package detect

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	reviewVendors = []vendorNeedles{
		{"Trustpilot", []string{"widget.trustpilot.com", "trustpilot-widget", "trustpilot.com/review/", "trustpilot.com/evaluate"}},
		{"G2", []string{"g2.com/products/", "images.g2crowd.com", "g2crowd.com", "widget.g2.com"}},
		{"Capterra", []string{"capterra.com/p/", "capterra.com/reviews", "badges.capterra.com", "assets.capterra.com", "capterra.com/badge"}},
		{"TrustRadius", []string{"trustradius.com/products", "trustradius.com/badge", "trustradius-widget", "widget.trustradius.com"}},
		{"Gartner Peer Insights", []string{"gartner.com/reviews", "gartner.com/peer-insights", "gartner.com/en/peer-insights"}},
		{"Clutch", []string{"widget.clutch.co", "clutch.co/profile", "clutch-widget"}},
		{"Yelp", []string{"yelp.com/biz/", "yelp.com/embed"}},
		{"BBB", []string{"bbb.org"}},
		{"Trustindex", []string{"trustindex.io"}},
		{"EmbedSocial", []string{"embedsocial.com"}},
		{"Reviews.io", []string{"reviews.io", "reviews.co.uk"}},
		{"Yotpo", []string{"yotpo.com", "yotpo-"}},
		{"Judge.me", []string{"judge.me", "jdgm-"}},
		{"Okendo", []string{"okendo.io", "okereviews", "okewidget"}},
		{"Stamped", []string{"stamped.io", "stamped-reviews", "stamped-main-widget"}},
		{"Bazaarvoice", []string{"bazaarvoice.com", "bv-review", "bvapi"}},
		{"PowerReviews", []string{"powerreviews.com"}},
		{"Birdeye", []string{"birdeye.com"}},
		{"Podium", []string{"reviews.podium.com", "podium.com/reviews"}},
		{"Tripadvisor", []string{"tripadvisor.", "jscache.com/wejs"}},
		{"HomeAdvisor", []string{"homeadvisor.com/rated"}},
		{"PagesJaunes", []string{"pagesjaunes.fr/pros/"}},
		{"Avis Vérifiés", []string{"avis-verifies.com", "widgetavisverifies", "cl.avis-verifies.com"}},
		{"ProvenExpert", []string{"provenexpert.com"}},
		{"Feefo", []string{"feefo.com"}},
		{"eKomi", []string{"ekomi.de", "ekomi.com", "ekomi-"}},
		{"Kiyoh", []string{"kiyoh.com", "kiyoh.nl"}},
		{"Trusted Shops", []string{"trustedshops.", "widgets.trustedshops"}},
		{"Qualizorg", []string{"qualizorgwidget.nl"}},
		{"OMR Reviews", []string{"omr.com/de/reviews", "omr.com/en/reviews"}},
	}
)

var (
	defaultReviewKinds = []string{"script", "iframe", "img", "class", "form", "source", "embed", "object", "video"}
	reviewKinds        = map[string][]string{
		"Trustpilot":  {"iframe", "class"},
		"Yelp":        {"script", "iframe"},
		"Clutch":      {"script", "iframe", "class"},
		"PagesJaunes": {},
		"HomeAdvisor": {},
	}
	badgeVendors    = []string{"BBB"}
	reviewInvite    = regexp.MustCompile(`(?i)write-?review|/evaluate|leave (?:us )?a review|write a review|review us`)
	reviewEmbedPath = regexp.MustCompile(`(?i)(?:^|[^a-z])reviews?`)
)

const maxLinkContext = 200

func detectReviews(snapshot model.Snapshot, findings *Findings) {
	for _, page := range contentPages(snapshot) {
		list := assets(page)
		reviewWidgets(page, list, findings)
		detectGoogleReviews(page, list, findings)
		detectRatingText(page, findings)
		detectTestimonials(page, list, findings)
	}
}

func reviewWidgets(page model.Page, list []asset, findings *Findings) {
	pageAddress := pageURL(page)
	for _, vendor := range reviewVendors {
		if slices.Contains(badgeVendors, vendor.Name) {
			continue
		}
		kinds := defaultReviewKinds
		if restricted, ok := reviewKinds[vendor.Name]; ok {
			kinds = restricted
		}
		if item, ok := matchReviewAsset(list, kinds, vendor.Needles...); ok {
			setTrue(findings, "has_reviews", model.ConfidenceHigh, model.MethodCode, proof("reviews.vendor_asset", pageAddress, vendor.Name+": "+item.Value, item.Value))
		}
	}
	reviewLinks(page, findings)
	reviewEmbeds(page, list, findings)
	if kind, matched, ok := aggregateRating(page); ok {
		setTrue(findings, "has_reviews", model.ConfidenceMedium, model.MethodCode, proof("reviews.jsonld_rating", pageAddress, "structured data: "+kind, matched))
	}
}

func matchReviewAsset(list []asset, kinds []string, needles ...string) (asset, bool) {
	for _, item := range list {
		if !slices.Contains(kinds, item.Kind) {
			continue
		}
		for _, needle := range needles {
			if !containsBounded(item.Value, needle) {
				continue
			}
			if reviewInvite.MatchString(item.Value) {
				break
			}
			if item.Kind == "img" || item.Kind == "class" {
				item.Value = fieldWith(item.Value, needle)
			}
			return item, true
		}
	}
	return asset{}, false
}

func reviewLinks(page model.Page, findings *Findings) {
	document(page).Find("a[href]").EachWithBreak(func(_ int, anchor *goquery.Selection) bool {
		href := lowerAttr(anchor, "href")
		vendor, ok := reviewVendor(href)
		if !ok || slices.Contains(badgeVendors, vendor) || reviewInvite.MatchString(href) {
			return true
		}
		label, ok := reviewLinkLabel(anchor)
		if !ok {
			return true
		}
		setTrue(findings, "has_reviews", model.ConfidenceMedium, model.MethodLink, proof("reviews.vendor_link", pageURL(page), vendor+": "+href+" ("+label+")", href))
		return false
	})
}

func reviewVendor(href string) (string, bool) {
	for _, vendor := range reviewVendors {
		for _, needle := range vendor.Needles {
			if containsBounded(href, needle) {
				return vendor.Name, true
			}
		}
	}
	return "", false
}

func reviewLinkLabel(anchor *goquery.Selection) (string, bool) {
	parts := []string{anchor.Text(), anchor.AttrOr("aria-label", ""), anchor.AttrOr("title", "")}
	anchor.Find("img").Each(func(_ int, image *goquery.Selection) {
		parts = append(parts, image.AttrOr("alt", ""))
	})
	label := normalize(strings.Join(parts, " "))
	if parent := normalize(anchor.Parent().Text()); len(parent) <= maxLinkContext {
		label = normalize(label + " " + parent)
	}
	if reviewInvite.MatchString(label) || !reviewTerms.MatchString(label) {
		return "", false
	}
	return label, true
}

func reviewEmbeds(page model.Page, list []asset, findings *Findings) {
	base, err := url.Parse(pageURL(page))
	if err != nil {
		return
	}
	for _, item := range list {
		if item.Kind != "iframe" || reviewInvite.MatchString(item.Value) {
			continue
		}
		target, err := base.Parse(item.Value)
		if err != nil || target.Hostname() == "" || registeredDomain(target.Hostname()) == registeredDomain(base.Hostname()) {
			continue
		}
		if reviewEmbedPath.MatchString(target.EscapedPath()) {
			setTrue(findings, "has_reviews", model.ConfidenceMedium, model.MethodCode, proof("reviews.review_embed", pageURL(page), "review iframe: "+item.Value, item.Value))
			return
		}
	}
}

func aggregateRating(page model.Page) (string, string, bool) {
	if kind, matched := ldRating(page); kind != "" {
		return kind, matched, true
	}
	found := ""
	document(page).Find("[itemtype]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		if kind := strings.TrimSpace(selection.AttrOr("itemtype", "")); strings.Contains(strings.ToLower(kind), "schema.org/aggregaterating") {
			found = kind
			return false
		}
		return true
	})
	return "microdata " + found, found, found != ""
}

func ldRating(page model.Page) (string, string) {
	kind, matched := "", ""
	text := scrubMarkdown(pageText(page))
	ldWalk(page, func(object map[string]any, _ bool) {
		if kind != "" {
			return
		}
		if found := objectRating(object); found != "" {
			if hit, ok := ratingVisible(text, object); ok {
				kind, matched = found, hit.matched
			}
		}
	})
	return kind, matched
}

func ratingVisible(text string, object map[string]any) (textHit, bool) {
	for _, rating := range ratingObjects(object) {
		for _, key := range []string{"ratingValue", "reviewCount", "ratingCount"} {
			if hit, ok := visibleNumber(text, numberForms(rating[key])); ok {
				return hit, true
			}
		}
	}
	return textHit{}, false
}

func ratingObjects(object map[string]any) []map[string]any {
	list := []map[string]any{object}
	for _, key := range []string{"aggregateRating", "review"} {
		switch nested := object[key].(type) {
		case map[string]any:
			list = append(list, nested)
		case []any:
			for _, item := range nested {
				if entry, ok := item.(map[string]any); ok {
					list = append(list, entry)
				}
			}
		}
	}
	return list
}

func objectRating(object map[string]any) string {
	for _, kind := range ldTypes(object) {
		if kind == "aggregaterating" || kind == "review" {
			return "JSON-LD " + kind
		}
	}
	if _, ok := object["aggregateRating"]; ok {
		return "JSON-LD aggregateRating"
	}
	if _, ok := object["review"]; ok {
		return "JSON-LD review"
	}
	return ""
}
