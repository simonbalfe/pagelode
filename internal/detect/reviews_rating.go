package detect

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	ratingReviewAfter  = 60
	ratingReviewBefore = 30
)

var (
	reviewTerms = words(
		"review", "reviews", "rating", "ratings", "rated", "stars", "★", "⭐", "trustpilot",
		"omdömen", "omdöme", "kundomdömen", "recensioner", "recension",
		"avis", "bewertungen", "bewertung", "rezensionen", "kundenbewertungen",
		"recensioni", "recensione", "valutazioni", "ressenyes", "ressenya", "opiniones", "opinión", "reseñas", "reseña", "valoraciones",
		"opinie", "opinii", "beoordelingen", "beoordeling", "recensies",
		"anmeldelser", "anmeldelse", "vurderinger", "arvostelua", "arvostelut", "arvostelujen", "arvosteluja",
		"avaliações", "avaliação", "avaliacoes", "avaliacao", "hodnocení", "отзывов", "отзывы", "отзыв", "değerlendirme", "yorum",
	)
	reviewSources = words(
		"review", "reviews", "ratings", "trustpilot", "google", "yelp", "tripadvisor", "facebook", "feefo", "provenexpert", "trustindex",
		"omdömen", "omdöme", "kundomdömen", "recensioner", "recension",
		"avis", "bewertungen", "bewertung", "rezensionen", "kundenbewertungen",
		"recensioni", "recensione", "valutazioni", "ressenyes", "ressenya", "opiniones", "opinión", "reseñas", "reseña", "valoraciones",
		"opinie", "opinii", "beoordelingen", "beoordeling", "recensies",
		"anmeldelser", "anmeldelse", "vurderinger", "arvostelua", "arvostelut", "arvostelujen", "arvosteluja",
		"avaliações", "avaliação", "avaliacoes", "avaliacao", "hodnocení", "отзывов", "отзывы", "отзыв", "değerlendirme", "yorum",
	)
	markdownMarks = strings.NewReplacer("\\", " ", "**", "")
	visibleRating = regexp.MustCompile(`(?:^|[^\pN.,$€£¥])(?P<word>(?:[1-5](?:[.,]\d{1,2})?\s*(?:/|out of|of|von|sur|su|av|de|z)\s*5|[1-4][.,]\d{1,2}|5[.,]00?))(?:[^\pN%€$£]|$)`)
)

func scrubMarkdown(text string) string {
	return markdownMarks.Replace(markdownLink.ReplaceAllString(text, "$1"))
}

func ratingText(text string) (textHit, bool) {
	text = scrubMarkdown(text)
	word := visibleRating.SubexpIndex("word")
	for _, location := range visibleRating.FindAllStringSubmatchIndex(text, -1) {
		if hit, ok := reviewNear(text, location[2*word], location[2*word+1]); ok && reviewSourceNear(text, location[2*word], location[2*word+1]) {
			return hit, true
		}
	}
	return textHit{}, false
}

func reviewSourceNear(text string, start int, end int) bool {
	from := max(start-ratingReviewBefore, 0)
	for from < start && !utf8Start(text[from]) {
		from++
	}
	return reviewSources.MatchString(text[from:min(end+ratingReviewAfter, len(text))])
}

func reviewNear(text string, start int, end int) (textHit, bool) {
	word := reviewTerms.SubexpIndex("word")
	after := text[end:min(end+ratingReviewAfter, len(text))]
	if location := reviewTerms.FindStringSubmatchIndex(after); location != nil {
		stop := end + location[2*word+1]
		return textHit{snippet: snippet(text, start, stop), matched: strings.TrimSpace(text[start:stop])}, true
	}
	from := max(start-ratingReviewBefore, 0)
	for from < start && !utf8Start(text[from]) {
		from++
	}
	if location := reviewTerms.FindStringSubmatchIndex(text[from:start]); location != nil {
		first := from + location[2*word]
		return textHit{snippet: snippet(text, first, end), matched: strings.TrimSpace(text[first:end])}, true
	}
	return textHit{}, false
}

func numberForms(value any) []string {
	var raw string
	switch typed := value.(type) {
	case string:
		raw = strings.TrimSpace(typed)
	case float64:
		raw = strconv.FormatFloat(typed, 'f', -1, 64)
	}
	number, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64)
	if err != nil || number <= 0 {
		return nil
	}
	plain := strconv.FormatFloat(number, 'f', -1, 64)
	forms := []string{plain, strings.ReplaceAll(plain, ".", ",")}
	if !strings.Contains(plain, ".") {
		forms = append(forms, plain+".0", plain+",0")
	}
	return append(forms, raw)
}

func visibleNumber(text string, forms []string) (textHit, bool) {
	for _, form := range forms {
		for offset := 0; offset < len(text); {
			found := strings.Index(text[offset:], form)
			if found < 0 {
				break
			}
			start := offset + found
			end := start + len(form)
			offset = end
			if numberBoundary(text, start, end) {
				if hit, ok := reviewNear(text, start, end); ok {
					return hit, true
				}
			}
		}
	}
	return textHit{}, false
}

func numberBoundary(text string, start int, end int) bool {
	if previous, _ := utf8.DecodeLastRuneInString(text[:start]); strings.ContainsRune("0123456789.,$€£¥", previous) {
		return false
	}
	next, size := utf8.DecodeRuneInString(text[end:])
	if strings.ContainsRune("0123456789%€$£¥", next) {
		return false
	}
	if strings.ContainsRune(".,", next) {
		following, _ := utf8.DecodeRuneInString(text[end+size:])
		return following < '0' || following > '9'
	}
	return true
}

func detectRatingText(page model.Page, findings *Findings) {
	if page.PageType == model.PageTrust {
		return
	}
	if hit, ok := ratingText(pageText(page)); ok {
		setTrue(findings, "has_reviews", model.ConfidenceMedium, model.MethodText, hitProof("reviews.rating_text", pageURL(page), hit))
	}
}
