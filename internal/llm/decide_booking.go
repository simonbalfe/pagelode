package llm

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxBookingLinks = 8
	maxBookingLines = 4
)

var (
	bookingClearable = []string{"booking.anchor", "booking.vendor_link"}
	bookingCue       = regexp.MustCompile(`(?i)\bbook|\breserv(?:e|es|ation|ations|ar|a)\b|appointment|schedul|agend|\btermin|rendez-?vous|\brdv\b|prenot|\bboka|bestil|\bcita\b`)
	bookingURLCue    = regexp.MustCompile(`(?i)(?:^|[^a-z])book|reserve|reservation|reserva|appointment|schedul|agend|termin|rendez|prenot|boka|bestil`)
	bookingWords     = regexp.MustCompile(`(?i)\bbook(?:ing|ings|s)?\b|\breserv(?:e|es|ation|ations|ar|a)\b|appointment|schedule|agend|\btermin|rendez-?vous|prenot|\bboka|bestil`)
	bookingHost      = regexp.MustCompile(`(?i)calendly|acuityscheduling|squareup\.com|square\.site|setmore|mindbody|vagaro|glossgenius|booksy|fresha|opentable|resy\.com|exploretock|simplybook|timely|janeapp|zocdoc|schedulicity|appointy|cal\.com|tidycal|reservio|treatwell`)
)

var bookingDecision = decision{
	key:      keyBooking,
	question: "Can a visitor book a time slot, appointment, class, table or other reservation online on this site, through its own booking page or an external booking tool? A contact, enquiry or quote form, a phone number, an email address, books as publications and general words about scheduling or reservations do not count. answer is true or false; quote is the snippet text that shows it.",
	budget:   700,
	gather:   flagGather(keyBooking, bookingClearable, bookingRuleSnippet, bookingSnippets),
	schema:   flagSchema(),
}

func bookingRuleSnippet(proof model.Proof) snippet {
	return snippet{url: proof.URL, text: linkText(proof.Snippet, proof.URL)}
}

func linkText(anchor string, target string) string {
	if anchor = collapse(anchor); anchor == "" {
		return target
	}
	return anchor + " -> " + target
}

type bookingLink struct {
	score int
	entry snippet
}

func bookingSnippets(snapshot model.Snapshot) []snippet {
	snippets := bookingLinks(snapshot)
	pages := pagesFor(snapshot, map[string]int{model.PageProducts: 3}, model.PageHome, model.PageContact, model.PageProducts, model.PageAbout, model.PagePricing)
	count := 0
	for _, page := range pages {
		for _, line := range contentLines(bodyMarkdown(page)) {
			if location := bookingWords.FindStringIndex(line); location != nil && count < maxBookingLines {
				snippets = append(snippets, snippet{url: pageURL(page), text: around(line, location[0], location[1], snippetContext)})
				count++
			}
		}
	}
	return snippets
}

func bookingLinks(snapshot model.Snapshot) []snippet {
	var found []bookingLink
	seen := map[string]bool{}
	for _, link := range snapshot.Links {
		if skippedScheme(link.HrefRaw) || deepSitemapLink(link) {
			continue
		}
		score := bookingScore(link)
		key := strings.ToLower(link.AnchorText + "\x00" + link.URLNormalized)
		if score == 0 || seen[key] {
			continue
		}
		seen[key] = true
		found = append(found, bookingLink{score: score, entry: snippet{url: link.URLNormalized, text: linkText(link.AnchorText, link.URLNormalized)}})
	}
	slices.SortStableFunc(found, func(a bookingLink, b bookingLink) int { return b.score - a.score })
	snippets := make([]snippet, 0, maxBookingLinks)
	for _, item := range found[:min(len(found), maxBookingLinks)] {
		snippets = append(snippets, item.entry)
	}
	return snippets
}

func skippedScheme(href string) bool {
	lowered := strings.ToLower(strings.TrimSpace(href))
	return strings.HasPrefix(lowered, "mailto:") || strings.HasPrefix(lowered, "tel:") || strings.HasPrefix(lowered, "javascript:")
}

func bookingScore(link model.Link) int {
	target := strings.ToLower(link.URLNormalized)
	host := target
	if parsed, err := url.Parse(target); err == nil {
		host = parsed.Host
	}
	score := 0
	if bookingHost.MatchString(host) {
		score += 3
	}
	if bookingCue.MatchString(link.AnchorText) {
		score += 2
	}
	if bookingURLCue.MatchString(target) {
		score++
	}
	return score
}

func deepSitemapLink(link model.Link) bool {
	if link.Region != model.RegionSitemap {
		return false
	}
	parsed, err := url.Parse(link.URLNormalized)
	return err != nil || strings.Count(strings.Trim(parsed.Path, "/"), "/") > 1
}
