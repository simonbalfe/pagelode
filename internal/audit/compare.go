package audit

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/simonbalfe/pagelode/internal/detect"
)

const trueItem = "true"

func text(value any) string {
	if value == nil {
		return ""
	}
	if typed, ok := value.(string); ok {
		return typed
	}
	return fmt.Sprint(value)
}

func rawItems(value any) []string {
	switch typed := value.(type) {
	case nil:
		return nil
	case []any:
		items := make([]string, 0, len(typed))
		for _, item := range typed {
			items = append(items, text(item))
		}
		return items
	case bool:
		return nil
	case float64:
		return []string{strconv.FormatFloat(typed, 'f', -1, 64)}
	case string:
		if typed == "" {
			return nil
		}
		return []string{typed}
	}
	return []string{fmt.Sprint(value)}
}

func detectorItems(definition Definition, value any) []string {
	if definition.Kind == detect.Bool {
		if truth, ok := value.(bool); ok && truth {
			return []string{trueItem}
		}
		return nil
	}
	return canonicalItems(rawItems(value))
}

func judgeItems(definition Definition, answer Answer) []string {
	if definition.Kind != detect.Bool {
		return canonicalItems(answer.Values)
	}
	if answer.Answer == answerYes {
		return []string{trueItem}
	}
	return nil
}

func canonicalItems(values []string) []string {
	items := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		item := strings.Join(strings.Fields(strings.ToLower(value)), " ")
		if item != "" && !seen[item] {
			seen[item] = true
			items = append(items, item)
		}
	}
	return items
}

func itemsMatch(definition Definition, a string, b string) bool {
	if a == b {
		return true
	}
	if definition.Kind == detect.Number || definition.Kind == detect.Int {
		left, leftErr := strconv.ParseFloat(strings.ReplaceAll(a, ",", ""), 64)
		right, rightErr := strconv.ParseFloat(strings.ReplaceAll(b, ",", ""), 64)
		if leftErr != nil || rightErr != nil {
			return false
		}
		return math.Abs(left-right) <= definition.Tolerance*math.Max(math.Abs(left), math.Abs(right))
	}
	if definition.Match == matchContains {
		left, right := alphanumeric(a), alphanumeric(b)
		if left == "" || right == "" || !hasWord(contentTokens(a)) || !hasWord(contentTokens(b)) {
			return false
		}
		return strings.Contains(left, right) || strings.Contains(right, left) || tokenSubset(a, b)
	}
	return false
}

var fillerTokens = map[string]bool{"award": true, "awards": true, "winner": true, "winners": true, "the": true, "of": true, "for": true, "and": true}

func contentTokens(value string) map[string]bool {
	tokens := map[string]bool{}
	for _, field := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if !fillerTokens[field] {
			tokens[field] = true
		}
	}
	return tokens
}

func hasWord(tokens map[string]bool) bool {
	for token := range tokens {
		if strings.IndexFunc(token, unicode.IsLetter) >= 0 {
			return true
		}
	}
	return false
}

func tokenSubset(a string, b string) bool {
	small, large := contentTokens(a), contentTokens(b)
	if len(small) > len(large) {
		small, large = large, small
	}
	if !hasWord(small) {
		return false
	}
	for token := range small {
		if !large[token] {
			return false
		}
	}
	return true
}

func alphanumeric(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, value)
}

func contains(definition Definition, items []string, candidate string) bool {
	for _, item := range items {
		if itemsMatch(definition, item, candidate) {
			return true
		}
	}
	return false
}

const (
	statusAgreed     = "agreed"
	statusDisputed   = "disputed"
	statusNoEvidence = "no_evidence"
	statusIncomplete = "incomplete"
	sourceJudges     = "judges"
)

type Decision struct {
	Status   string   `json:"status"`
	Source   string   `json:"source"`
	Gold     []string `json:"gold"`
	Disputed []string `json:"disputed,omitempty"`
}

func effectiveAnswer(definition Definition, answer Answer) string {
	if answer.Answer == answerYes && !definition.QuoteOptional && len(answer.Verified) == 0 {
		return answerUnknown
	}
	return answer.Answer
}

func decide(definition Definition, answers []Answer) Decision {
	if len(answers) < 2 {
		return Decision{Status: statusIncomplete, Source: sourceJudges}
	}
	first, second := effectiveAnswer(definition, answers[0]), effectiveAnswer(definition, answers[1])
	if first == answerUnknown && second == answerUnknown {
		return Decision{Status: statusNoEvidence, Source: sourceJudges}
	}
	if first == answerUnknown || second == answerUnknown {
		return Decision{Status: statusDisputed, Source: sourceJudges}
	}
	left, right := judgeItems(definition, answers[0]), judgeItems(definition, answers[1])
	decision := Decision{Status: statusAgreed, Source: sourceJudges, Gold: []string{}}
	for _, item := range left {
		if contains(definition, right, item) {
			decision.Gold = append(decision.Gold, item)
		} else {
			decision.Disputed = append(decision.Disputed, item)
		}
	}
	for _, item := range right {
		if !contains(definition, left, item) {
			decision.Disputed = append(decision.Disputed, item)
		}
	}
	if definition.Kind != detect.List && len(decision.Disputed) > 0 {
		decision.Status = statusDisputed
		decision.Gold = nil
	}
	return decision
}

type Tally struct {
	TP int `json:"tp"`
	FP int `json:"fp"`
	FN int `json:"fn"`
	TN int `json:"tn"`
}

func compareItems(definition Definition, detected []string, decision Decision) Tally {
	var tally Tally
	if decision.Status != statusAgreed {
		return tally
	}
	for _, item := range detected {
		switch {
		case contains(definition, decision.Gold, item):
			tally.TP++
		case contains(definition, decision.Disputed, item):
		default:
			tally.FP++
		}
	}
	for _, item := range decision.Gold {
		if !contains(definition, detected, item) {
			tally.FN++
		}
	}
	if len(detected) == 0 && len(decision.Gold) == 0 && len(decision.Disputed) == 0 {
		tally.TN = 1
	}
	return tally
}
