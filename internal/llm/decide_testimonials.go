package llm

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	minQuoteChars     = 40
	maxQuoteChars     = 400
	maxAttribution    = 90
	maxHeadingChars   = 80
	headingBodyChars  = 280
	maxTestimonialHit = 8
	maxTestimonialPgs = 8
)

var (
	testimonialClearable = []string{"testimonials.container", "testimonials.heading", "testimonials.attributed_quote", "testimonials.review_card"}
	quoteOpener          = regexp.MustCompile(`^(?:>|["“„«‟])`)
	testimonialHeading   = regexp.MustCompile(`(?i)testimonial|what (?:our |my )?(?:customers?|clients?|members?|patients?|students?|parents?|users?|people|guests?|owners?)(?: are| is)? (?:say|saying)|what (?:people|they|others) (?:say|think)|kind words|(?:client|customer) (?:stories|love|feedback|reviews)|success stories|\breviews\b|hear from|loved by|feedback|kundenstimmen|bewertungen|referenzen|témoignages|temoignages|opiniones|reseñas|testimonios|recensioni|testimonianze|omdömen|recensies|referenties|depoimentos|\bopinie|anmeldelser|udtalelser|kundeomtaler`)
)

var testimonialsDecision = decision{
	key:      keyTestimonials,
	question: "Is any snippet a testimonial: words written or spoken by a named or identifiable customer, client, member, patient or student (or their company) about this company's products or services? Quotes without any attribution, quotes from the company's own team, press coverage, sayings, and the company describing itself do not count. answer is true or false; quote is the testimonial text copied from the snippet.",
	budget:   800,
	gather:   flagGather(keyTestimonials, testimonialClearable, func(proof model.Proof) snippet { return snippet{url: proof.URL, text: proof.Snippet} }, testimonialSnippets),
	schema:   flagSchema(),
}

func testimonialSnippets(snapshot model.Snapshot) []snippet {
	var snippets []snippet
	for _, page := range testimonialPages(snapshot) {
		lines := contentLines(bodyMarkdown(page))
		for index := range lines {
			if len(snippets) >= maxTestimonialHit*2 {
				return snippets
			}
			if text, ok := quoteBlock(lines, index); ok {
				snippets = append(snippets, snippet{url: pageURL(page), text: text})
			} else if text, ok := headingBlock(lines, index); ok {
				snippets = append(snippets, snippet{url: pageURL(page), text: text})
			}
		}
	}
	return snippets
}

func testimonialPages(snapshot model.Snapshot) []model.Page {
	var pages []model.Page
	for _, page := range snapshot.Pages {
		if usable(page) && page.PageType != model.PagePricing {
			pages = append(pages, page)
		}
	}
	return pages[:min(len(pages), maxTestimonialPgs)]
}

func quoteBlock(lines []string, index int) (string, bool) {
	line := lines[index]
	size := utf8.RuneCountInString(line)
	if size < minQuoteChars || size > maxQuoteChars || !quoteOpener.MatchString(line) {
		return "", false
	}
	text := strings.TrimSpace(strings.TrimPrefix(line, ">"))
	if index+1 < len(lines) {
		next := lines[index+1]
		if utf8.RuneCountInString(next) <= maxAttribution && !strings.HasPrefix(next, "#") {
			text += " " + next
		}
	}
	return text, true
}

func headingBlock(lines []string, index int) (string, bool) {
	title := strings.TrimSpace(strings.TrimLeft(lines[index], "# "))
	if utf8.RuneCountInString(title) > maxHeadingChars || !testimonialHeading.MatchString(title) {
		return "", false
	}
	text := title
	for _, next := range lines[index+1:] {
		if strings.HasPrefix(next, "#") || len(text) >= headingBodyChars {
			break
		}
		text += " " + next
	}
	return text, true
}
