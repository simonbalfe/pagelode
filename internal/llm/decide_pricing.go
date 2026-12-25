package llm

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxPriceLines     = 20
	maxPriceNeighbour = 80
	maxPriceFollowing = 2
)

var (
	estimateCue     = regexp.MustCompile(`(?i)\b(?:typical(?:ly)?|estimated?|for example|e\.g\.)\s`)
	addOnHeading    = regexp.MustCompile(`(?i)^#+\s*(?:optional\s+)?(?:add[\s-]?ons?|extras)\b`)
	planListHeading = regexp.MustCompile(`(?i)^#+\s*(?:plans?|pricing|compare|faq|frequently asked)\b`)
	billingNote     = regexp.MustCompile(`(?i)\bbilled\s+(?:annually|yearly|monthly|every)\b|\bsave\s+(?:up\s+to\s+)?\d+\s?%`)
)

var pricingDecision = decision{
	key:      keyPricing,
	question: pricingQuestion,
	budget:   2400,
	gather:   pricingSnippets,
	schema:   func([]snippet) map[string]any { return pricingSchema() },
}

func pricingSnippets(snapshot model.Snapshot, _ *detect.Findings) []snippet {
	var pricedLines, otherLines, faqLines []snippet
	for _, page := range pagesOf(snapshot, model.PagePricing, 2) {
		if detect.PlaceholderText(page.Markdown) {
			continue
		}
		lines := contentLines(bodyMarkdown(page))
		inAddOns, consumed := false, -1
		for index, line := range lines {
			if addOnHeading.MatchString(line) {
				inAddOns = true
			} else if planListHeading.MatchString(line) {
				inAddOns = false
			}
			if inAddOns || index <= consumed || !priceFigure.MatchString(line) {
				continue
			}
			text, last := priceBlock(lines, index)
			consumed = last
			if estimateCue.MatchString(text) {
				continue
			}
			entry := snippet{url: pageURL(page), text: text}
			switch {
			case strings.HasPrefix(line, "FAQ:"):
				faqLines = append(faqLines, entry)
			case recurringCue.MatchString(text):
				pricedLines = append(pricedLines, entry)
			default:
				otherLines = append(otherLines, entry)
			}
		}
	}
	if len(pricedLines)+len(otherLines)+len(faqLines) == 0 {
		pricedLines, _ = recurringLines(snapshot)
	}
	all := append(append(pricedLines, otherLines...), faqLines...)
	return all[:min(len(all), maxPriceLines)]
}

func priceBlock(lines []string, index int) (string, int) {
	text := lines[index]
	if index > 0 && len(lines[index-1]) <= maxPriceNeighbour && !priceFigure.MatchString(lines[index-1]) {
		text = lines[index-1] + " " + text
	}
	last := index
	for next := index + 1; next < len(lines) && next <= index+maxPriceFollowing && !recurringCue.MatchString(text); next++ {
		if len(lines[next]) > maxPriceNeighbour {
			break
		}
		text += " " + lines[next]
		last = next
	}
	if next := last + 1; next < len(lines) && len(lines[next]) <= maxPriceNeighbour && billingNote.MatchString(lines[next]) && !priceFigure.MatchString(lines[next]) {
		text += " " + lines[next]
		last = next
	}
	return text, last
}

func applyPricing(findings *detect.Findings, output *pricingOutput, input bundle) error {
	if output == nil {
		return nil
	}
	if len(output.Plans) == 0 {
		clearPrices(findings)
		return nil
	}
	prices, err := shownPrices(output.Plans, input)
	if err != nil {
		return err
	}
	switch {
	case hasRecurringPlan(prices):
		clearPrices(findings)
		setPrices(findings, dominantCurrency(prices))
	case onlyOneTime(prices):
		clearPrices(findings)
	}
	return nil
}

func clearPrices(findings *detect.Findings) {
	for _, attribute := range []string{"lowest_price_amount", "highest_price_amount", "has_pricing_with_amounts"} {
		findings.Remove(attribute)
	}
}

func onlyOneTime(prices []price) bool {
	if len(prices) == 0 {
		return false
	}
	for _, candidate := range prices {
		if candidate.period != periodOneTime {
			return false
		}
	}
	return true
}

func searchableText(input bundle) string {
	return strings.ToLower(collapse(input.content))
}
