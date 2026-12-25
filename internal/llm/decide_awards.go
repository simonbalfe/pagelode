package llm

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	keyAwards       = "awards"
	maxAwardAnswers = 5
	maxAwardWords   = 8
	maxAwardContext = 120
)

var (
	awardCue      = regexp.MustCompile(`(?i)\b(awards?|awarded|prizes?|winners?|won|finalists?|ranked|rankings?|recogni[sz]ed|recognition|honou?red|honou?rs?|accolades?|medal|of the year|best of|top \d+|certified best|preis\w*|prix|premios?|prêmios?|premi|nagrod\w*|priser?|auszeichnung\w*|ausgezeichnet|récompens\w*|distinci[oó]n|galardon\w*|onderscheiding\w*|utmärkelse\w*|vinnare|gewinner|sieger)\b|獎|奖`)
	awardPagePath = regexp.MustCompile(`(?i)(^|[/_.-])(awards?|recognitions?|accolades|prizes|honou?rs|auszeichnungen|premios|prix|preise|riconoscimenti|onderscheidingen)([/_.-]|$)`)

	awardsDecision = decision{
		key:      keyAwards,
		question: "Each snippet is a line of text or an image description ([img: ...]) from the company's home, about or awards pages. Return one entry per named business award, ranking, prize or recognition that the company itself won or received, at most 5, the clearest first. name is short, at most 8 words: the award's name as the snippet writes it, including who gives it (the awarding body, publication or programme) when the snippet says so, and its year when the snippet gives one, such as '2024 Best Builder Award' or 'Inc. 5000 2023'. Skip an entry whose snippet names neither the awarding body nor the award programme, such as a bare 'Platinum Award', 'Award of Recognition' or 'Winner 2021'. Skip awards given to a person (an employee, founder, chef, lawyer or student, including degrees and academic honours such as summa cum laude), student contests, awards won by the company's clients, shows, venues or products it works on, nominations, shortlists and finalist places, awards, contests and events the company runs, hosts or sponsors, rankings it promises to get for clients, partner tiers, certifications, grants and funding, review ratings and star scores, awards won by other companies or products it sells, and unnamed claims such as 'award-winning' or 'many awards'. quote is the text copied from the single snippet that names the award. Return an empty list when no snippet names an award the company won.",
		budget:   3000,
		gather:   awardSnippets,
		schema:   awardsSchema,
	}
)

func awardsSchema([]snippet) map[string]any {
	item := object(map[string]any{
		"name":  map[string]any{"type": "string"},
		"quote": map[string]any{"type": "string"},
	}, []string{"name", "quote"})
	return map[string]any{"type": "array", "items": item}
}

func awardSnippets(snapshot model.Snapshot, findings *detect.Findings) []snippet {
	var snippets []snippet
	if finding, ok := findings.Get(keyAwards); ok {
		for _, proof := range finding.Evidence {
			snippets = append(snippets, snippet{url: proof.URL, text: proof.Snippet})
		}
	}
	for _, page := range awardPages(snapshot) {
		lines := contentLines(bodyMarkdown(page))
		for index, line := range lines {
			if !awardCue.MatchString(line) {
				continue
			}
			text := line
			if index > 0 && utf8.RuneCountInString(lines[index-1]) <= maxAwardContext && utf8.RuneCountInString(line) <= maxAwardContext {
				text = strings.TrimLeft(lines[index-1], "# ") + listSeparator + line
			}
			snippets = append(snippets, snippet{url: pageURL(page), text: text})
		}
	}
	return snippets
}

func awardPages(snapshot model.Snapshot) []model.Page {
	var pages []model.Page
	for _, page := range snapshot.Pages {
		if !usable(page) || page.PageType == model.PageTeam {
			continue
		}
		if page.PageType == model.PageHome || page.PageType == model.PageAbout || awardPagePath.MatchString(urlPathOf(pageURL(page))) {
			pages = append(pages, page)
		}
	}
	return pages
}

func applyAwards(findings *detect.Findings, answers []customerAnswer, input decisionInput) {
	current, found := findings.Get(keyAwards)
	var names []string
	var proofs []model.Proof
	if found {
		names, _ = current.Value.([]string)
		proofs = append(proofs, current.Evidence...)
	}
	added := 0
	for _, answer := range answers {
		name := collapse(answer.Name)
		if name == "" || len(strings.Fields(name)) > maxAwardWords || namelessAward(name) || coveredAward(names, name) || detect.OwnName(input.snapshot, name) {
			continue
		}
		if notCompanyAward(name + " " + answer.Quote) {
			continue
		}
		verified := verifiedAward(input, name, answer.Quote)
		if len(verified) == 0 {
			continue
		}
		names = append(names, name)
		proofs = append(proofs, verified...)
		if added++; added == maxAwardAnswers {
			break
		}
	}
	if added == 0 {
		return
	}
	method := model.MethodLLM
	if found {
		method = current.Method
	}
	findings.Replace(detect.Finding{Attribute: keyAwards, Value: names, Confidence: model.ConfidenceHigh, Method: method, Evidence: proofs})
}

func coveredAward(names []string, name string) bool {
	tokens := awardWords(name)
	for _, existing := range names {
		other := awardWords(existing)
		if subsetOf(tokens, other) || subsetOf(other, tokens) {
			return true
		}
	}
	return false
}

func awardWords(text string) map[string]bool {
	words := map[string]bool{}
	for _, field := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !awardFiller[field] && !awardYearWord.MatchString(field) {
			words[field] = true
		}
	}
	return words
}

var (
	awardFiller   = map[string]bool{"award": true, "awards": true, "winner": true, "winners": true, "the": true, "of": true, "for": true, "and": true}
	awardYearWord = regexp.MustCompile(`^(19|20)\d\d$`)
)

func subsetOf(small map[string]bool, large map[string]bool) bool {
	if len(small) == 0 {
		return false
	}
	for word := range small {
		if !large[word] && !nearWord(word, large) {
			return false
		}
	}
	return true
}

func verifiedAward(input decisionInput, name string, quote string) []model.Proof {
	wanted := letterDigits(name)
	quoted := collapse(quote)
	if wanted == "" || quoted == "" || !strings.Contains(letterDigits(quoted), wanted) {
		return nil
	}
	for _, entry := range input.snippets {
		if strings.Contains(collapse(entry.text), quoted) {
			return input.bundle.verify(keyAwards, []string{quoted})
		}
	}
	return nil
}

func urlPathOf(address string) string {
	if parsed, err := url.Parse(address); err == nil {
		return parsed.Path
	}
	return ""
}

var awardGenericWords = map[string]bool{"award": true, "awards": true, "winner": true, "winners": true, "prize": true, "prizes": true, "first": true, "second": true, "third": true, "place": true, "category": true, "recognition": true, "honor": true, "honour": true, "gold": true, "silver": true, "bronze": true, "platinum": true, "best": true, "top": true, "year": true, "of": true, "the": true, "for": true, "in": true, "and": true, "a": true, "an": true, "new": true}

func namelessAward(name string) bool {
	for _, field := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !awardGenericWords[field] && strings.IndexFunc(field, unicode.IsLetter) >= 0 {
			return false
		}
	}
	return true
}

const minNearWord = 6

func nearWord(word string, words map[string]bool) bool {
	if len(word) < minNearWord {
		return false
	}
	for other := range words {
		if len(other) >= minNearWord && oneEditApart(word, other) {
			return true
		}
	}
	return false
}

func oneEditApart(a string, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i, j, edits := 0, 0, 0
	for i < len(a) && j < len(b) {
		if a[i] == b[j] {
			i, j = i+1, j+1
			continue
		}
		if edits++; edits > 1 {
			return false
		}
		if len(a) == len(b) {
			i++
		}
		j++
	}
	return edits+(len(b)-j)+(len(a)-i) <= 1
}

var notCompanyAwardText = regexp.MustCompile(`(?i)\b(our|your|for|with) (clients?|customers?)\b|\bclients?'s?\b|\bstudents?\b|\bmoot court\b|\bolympiad\b|\bschool (contest|competition)\b|\b(google|maps|seo|search)\b[^.]{0,40}(#\s?1|number one|top \d+|first page)|(#\s?1|number one|first page)[^.]{0,40}\b(google|maps|search)\b|\brank(s|ing)? (you|your)\b`)

func notCompanyAward(text string) bool {
	return notCompanyAwardText.MatchString(text)
}
