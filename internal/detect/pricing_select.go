package detect

import (
	"math"
	"strconv"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

func hasAmounts(cards []planCard) bool {
	for _, card := range cards {
		if card.Price != nil && card.High > 0 {
			return true
		}
	}
	return false
}

func cardFlags(cards []planCard, findings *Findings) {
	for _, card := range cards {
		if card.Price != nil && card.High > 0 && !card.Usage && (card.Price.Period == "month" || card.Price.Period == "year") {
			setTrue(findings, "has_subscriptions", model.ConfidenceHigh, model.MethodCode, cardProof("pricing.plan_card_recurring_price", card))
		}
	}
}

func setAmounts(cards []planCard, findings *Findings) {
	candidates := amountCandidates(cards)
	if len(candidates) == 0 {
		return
	}
	var proofs []model.Proof
	for _, card := range candidates[:min(len(candidates), 5)] {
		proofs = append(proofs, cardProof("pricing.plan_card_amount", card))
	}
	setTrue(findings, "has_pricing_with_amounts", model.ConfidenceHigh, model.MethodCode, proofs...)
	recurring := recurringCards(candidates)
	if len(recurring) == 0 {
		return
	}
	lowest, highest := priceExtremes(recurring)
	if lowest >= 0 {
		priceSetter(findings, recurring[lowest])("lowest_price_amount", roundCents(recurring[lowest].Low))
	}
	priceSetter(findings, recurring[highest])("highest_price_amount", roundCents(recurring[highest].High))
}

func recurringCards(cards []planCard) []planCard {
	var monthly, derived []planCard
	for _, card := range cards {
		switch {
		case !card.Monthly || card.Usage:
		case card.Derived:
			derived = append(derived, card)
		default:
			monthly = append(monthly, card)
		}
	}
	if len(monthly) > 0 {
		return monthly
	}
	return derived
}

func amountCandidates(cards []planCard) []planCard {
	currency := dominantCurrency(cards)
	var monthly, other []planCard
	for _, card := range cards {
		if card.Price == nil || card.High <= 0 || card.Currency != currency {
			continue
		}
		if card.Monthly {
			monthly = append(monthly, card)
		} else {
			other = append(other, card)
		}
	}
	if len(monthly) == 0 {
		return other
	}
	return monthly
}

func priceExtremes(candidates []planCard) (int, int) {
	lowest, highest := -1, -1
	for i, card := range candidates {
		if card.Low > 0 && (lowest < 0 || card.Low < candidates[lowest].Low) {
			lowest = i
		}
		if highest < 0 || card.High > candidates[highest].High {
			highest = i
		}
	}
	return lowest, highest
}

func priceSetter(findings *Findings, card planCard) func(string, any) {
	confidence := model.ConfidenceHigh
	rule := "pricing.plan_card_price"
	if card.Derived {
		confidence = model.ConfidenceMedium
		rule = "pricing.plan_card_derived_price"
	}
	evidence := []model.Proof{cardProof(rule, card)}
	return func(attribute string, value any) {
		findings.Set(Finding{Attribute: attribute, Value: value, Confidence: confidence, Method: model.MethodCode, Evidence: evidence})
	}
}

func roundCents(amount float64) float64 {
	return math.Round(amount*100) / 100
}

func cardProof(rule string, card planCard) model.Proof {
	if card.Label != "" {
		rule += "_toggle_variant"
	}
	matched := card.Name
	if card.Price != nil && card.Price.Raw != "" {
		matched = card.Price.Raw
	}
	return proof(rule, card.Source, cardSummary(card), matched)
}

func dominantCurrency(cards []planCard) string {
	counts := map[string]int{}
	var order []string
	for _, card := range cards {
		if card.Price == nil || card.High <= 0 {
			continue
		}
		if counts[card.Currency] == 0 {
			order = append(order, card.Currency)
		}
		counts[card.Currency]++
	}
	best := ""
	for _, currency := range order {
		if best == "" || counts[currency] > counts[best] {
			best = currency
		}
	}
	return best
}

func cardSummary(card planCard) string {
	var parts []string
	if card.Label != "" {
		parts = append(parts, "["+card.Label+"]")
	}
	if card.Name != "" {
		parts = append(parts, card.Name+":")
	}
	switch {
	case card.Price != nil:
		parts = append(parts, card.Price.Raw)
		if card.Derived {
			parts = append(parts, "per year ÷ 12 = "+strconv.FormatFloat(math.Round(card.Low*100)/100, 'f', -1, 64)+" per month (derived)")
		}
		if card.Price.AnnualBilled {
			parts = append(parts, "(billed annually)")
		}
	case card.Custom:
		parts = append(parts, "custom")
	case card.Free:
		parts = append(parts, "free")
	}
	text := card.Text
	if len(text) > 160 {
		text = strings.ToValidUTF8(text[:160], "")
	}
	parts = append(parts, "| "+text)
	return strings.Join(parts, " ")
}
