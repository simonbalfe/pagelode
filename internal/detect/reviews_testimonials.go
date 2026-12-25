package detect

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	testimonialHeading = regexp.MustCompile(`\btestimonials?\b|\bwhat (our |my )?(customers|clients|users|people|members|patients) (are )?say(ing)?\b|\bhear from (our )?(customers|clients)\b|\bkind words\b|\bclient love\b|\bcustomer love\b|\bloved by\b`)
	quoteWords         = regexp.MustCompile(`\S+`)
	reviewCardClass    = regexp.MustCompile(`(?i)(?:^|[-_ ])(?:reviews?|review-?(?:text|card|content|body|copy|item|slide)|testi|testimonios?|testemunhos?|depoimentos?|avis|t[ée]moignages?|kundenstimmen|recensioni?|opiniones?)(?:[-_ ]|$)`)
	testimonialVendors = []vendorNeedles{
		{"Senja", []string{"senja.io", "senja-embed"}},
		{"Testimonial.to", []string{"testimonial.to"}},
		{"Shapo", []string{"shapo.io"}},
		{"Trustmary", []string{"trustmary.com"}},
		{"Famewall", []string{"famewall.io"}},
		{"Endorsal", []string{"endorsal.io"}},
		{"Boast", []string{"boast.io"}},
		{"Spectoos", []string{"spectoos.com"}},
		{"Strong Testimonials", []string{"strong-testimonials", "wpmtst-"}},
	}
	socialEmbedClasses = map[string]bool{"twitter-tweet": true, "instagram-media": true, "tiktok-embed": true, "reddit-card": true, "bluesky-embed": true, "text-post-media": true}
)

const (
	quoteMinWords      = 8
	headingMaxLength   = 80
	attributionMaxSize = 120
)

func detectTestimonials(page model.Page, list []asset, findings *Findings) {
	url := pageURL(page)
	doc := document(page)
	if text, ok := firstQuote(doc.Find("[class*=testimonial], [id*=testimonial], [class*=Testimonial], [id*=Testimonial]")); ok {
		setTrue(findings, "has_testimonials", model.ConfidenceMedium, model.MethodCode, proof("testimonials.container", url, text, "[class*=testimonial]"))
	}
	if text, ok := testimonialTitle(doc.Find("h1, h2, h3, h4, h5, h6")); ok {
		setTrue(findings, "has_testimonials", model.ConfidenceMedium, model.MethodText, proof("testimonials.heading", url, text, testimonialHeading.FindString(text)))
	}
	if text, ok := firstQuote(reviewCards(doc)); ok {
		setTrue(findings, "has_testimonials", model.ConfidenceMedium, model.MethodCode, proof("testimonials.review_card", url, text, "[class*=review]"))
	}
	if text, author, ok := attributedQuote(doc.Find("blockquote")); ok {
		setTrue(findings, "has_testimonials", model.ConfidenceMedium, model.MethodCode, proof("testimonials.attributed_quote", url, text+" — "+author, author))
	}
	testimonialWidgets(url, list, findings)
}

func testimonialWidgets(url string, list []asset, findings *Findings) {
	own := strings.ToLower(hostOf(url))
	for _, vendor := range testimonialVendors {
		item, ok := assetMatch(list, vendor.Needles...)
		if !ok || ownVendor(own, vendor) {
			continue
		}
		confidence := model.ConfidenceHigh
		if item.method() == model.MethodLink {
			confidence = model.ConfidenceMedium
		}
		setTrue(findings, "has_testimonials", confidence, item.method(), proof("testimonials.vendor_asset", url, vendor.Name+": "+item.Value, item.Value))
	}
}

func ownVendor(host string, vendor vendorNeedles) bool {
	for _, needle := range vendor.Needles {
		if hostHasSuffix(host, needle) {
			return true
		}
	}
	return false
}

func firstQuote(candidates *goquery.Selection) (string, bool) {
	quote, found := "", false
	candidates.EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		text := blockText(selection)
		quote, found = text, longQuote(text)
		return !found
	})
	return quote, found
}

func attributedQuote(quotes *goquery.Selection) (string, string, bool) {
	text, author, found := "", "", false
	quotes.EachWithBreak(func(_ int, quote *goquery.Selection) bool {
		if socialEmbed(quote) {
			return true
		}
		text = blockText(quote)
		author = quoteAuthor(quote)
		found = author != "" && longQuote(text)
		return !found
	})
	return text, author, found
}

func quoteAuthor(quote *goquery.Selection) string {
	candidates := quote.Find("cite, footer, figcaption")
	if figure := quote.Parent(); goquery.NodeName(figure) == "figure" {
		candidates = candidates.AddSelection(figure.ChildrenFiltered("figcaption"))
	}
	author := ""
	candidates.EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		text := strings.Trim(blockText(selection), " -–—―")
		if text != "" && len(text) <= attributionMaxSize {
			author = text
		}
		return author == ""
	})
	return author
}

func socialEmbed(quote *goquery.Selection) bool {
	if quote.Find("iframe").Length() > 0 {
		return true
	}
	for _, class := range strings.Fields(lowerAttr(quote, "class")) {
		if socialEmbedClasses[class] {
			return true
		}
	}
	return false
}

func longQuote(text string) bool {
	return len(quoteWords.FindAllString(text, quoteMinWords)) >= quoteMinWords
}

func testimonialTitle(headings *goquery.Selection) (string, bool) {
	title, found := "", false
	headings.EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		text := normalize(selection.Text())
		title, found = text, len(text) <= headingMaxLength && testimonialHeading.MatchString(text)
		return !found
	})
	return title, found
}

func reviewCards(doc *goquery.Document) *goquery.Selection {
	return doc.Find("[class]").FilterFunction(func(_ int, selection *goquery.Selection) bool {
		return reviewCardClass.MatchString(selection.AttrOr("class", "")) && selection.Closest(pageChrome).Length() == 0
	})
}
