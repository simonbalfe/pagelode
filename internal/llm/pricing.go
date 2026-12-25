package llm

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	periodMonth   = "month"
	periodYear    = "year"
	periodOneTime = "one_time"
)

const usageTailChars = 24

var (
	usageRate     = regexp.MustCompile(`(?i)(?:\bper|/)\s*(?:\d[\d,.]*\s*k?\s*)?(?:gb|tb|mb|cu|request|message|credit|token|minute|min|hour|hr|call|sms|text|email|outcome|image|page|night|day|week|song|item|mau|event|conversation|character|word|session|lesson|class|visit|project|million|thousand|vcpu|branch|row|record|query|second)s?\b`)
	currencyAfter = regexp.MustCompile(`\p{Sc}`)
	thousandsRaw  = regexp.MustCompile(`(?i)\d\s?k\b`)
)

const pricingQuestion = "List the recurring plan prices the company charges for its own products or services, one entry for every plan or price tier shown, so the lowest and highest monthly plan price can be read from them. Give each plan only one price. When a plan shows both a price billed monthly and a price billed annually (billed yearly, billed annually, save 20%), give the price billed monthly, the plan's regular month-to-month price, and skip the annual one; give the annual price only when no monthly-billing price is shown for that plan. Skip struck-through regular prices. When a plan shows two prices side by side and says billed annually or save a percentage, the higher one is its monthly-billing price: give the higher one. When a plan shows an introductory price (first month, new customers) followed by its regular recurring price, give the regular recurring price. A price per seat or user per month is a monthly price. Leave plans empty when the snippets show no recurring plan prices, for example class, lesson, session, per night, per song or per project fees, rent, one-off product, course or service prices, typical or estimated spend, usage rates per request, message, GB or credit, utility rates and service charges (electricity, water, gas), donations and sponsorships, derived prices or prices of other companies. Prices for a longer commitment to the same plan (1-year plan, 3-year plan) are that plan's annual billing, not separate plans. A price for each extra member, user or item is an add-on, and so is a product priced only per year beside monthly plans, such as a domain name or domain privacy. Each entry has plan_name; amount, the numeric price with no currency symbol or thousands separator (the lowest number for ranges or starting-at prices, null when no number is shown); currency, an ISO 4217 code or null; billing_period, month (/mo, per month, monthly, every month), year (/yr, per year, annually), one_time (one-time, lifetime) or null when the unit is anything else, such as per night, day, week, hour, item or song, or is not shown; is_free; is_custom for custom, contact sales or get a quote tiers that show no price number; a tier that shows a price is not custom even when its button says contact sales; raw_price_text, the price text copied character for character from a snippet, for example $29/mo. Exclude struck-through prices, savings text, add-ons and FAQ amounts."

type plan struct {
	PlanName      string   `json:"plan_name"`
	Amount        *float64 `json:"amount"`
	Currency      *string  `json:"currency"`
	BillingPeriod *string  `json:"billing_period"`
	IsFree        bool     `json:"is_free"`
	IsCustom      bool     `json:"is_custom"`
	RawPriceText  string   `json:"raw_price_text"`
}

type pricingOutput struct {
	Plans []plan `json:"plans"`
}

type price struct {
	amount   float64
	currency string
	period   string
	raw      string
	url      string
	derived  bool
}

func pricingSchema() map[string]any {
	planSchema := object(map[string]any{
		"plan_name":      map[string]any{"type": "string"},
		"amount":         nullable("number"),
		"currency":       nullable("string"),
		"billing_period": map[string]any{"type": []string{"string", "null"}, "enum": []any{periodMonth, periodYear, periodOneTime, nil}},
		"is_free":        map[string]any{"type": "boolean"},
		"is_custom":      map[string]any{"type": "boolean"},
		"raw_price_text": map[string]any{"type": "string"},
	}, []string{"plan_name", "amount", "currency", "billing_period", "is_free", "is_custom", "raw_price_text"})
	return object(map[string]any{"plans": map[string]any{"type": "array", "items": planSchema}}, []string{"plans"})
}

func shownPrices(plans []plan, input bundle) ([]price, error) {
	searchable := searchableText(input)
	var prices []price
	for _, entry := range plans {
		if entry.BillingPeriod != nil {
			switch *entry.BillingPeriod {
			case periodMonth, periodYear, periodOneTime:
			default:
				return nil, fmt.Errorf("llm: pricing_plans has unknown billing_period %q", *entry.BillingPeriod)
			}
		}
		raw := collapse(entry.RawPriceText)
		if raw == "" || !strings.Contains(searchable, strings.ToLower(raw)) || !validAmount(entry.Amount, raw) || isUsageRate(searchable, raw) {
			continue
		}
		prices = append(prices, normalizePrice(entry, raw, input.sourceOf(raw)))
	}
	return prices, nil
}

func isUsageRate(searchable string, raw string) bool {
	lowered := strings.ToLower(raw)
	at := strings.Index(searchable, lowered)
	tail := searchable[at+len(lowered) : min(at+len(lowered)+usageTailChars, len(searchable))]
	if cut := currencyAfter.FindStringIndex(tail); cut != nil {
		tail = tail[:cut[0]]
	}
	return usageRate.MatchString(lowered + tail)
}

func validAmount(amount *float64, raw string) bool {
	return amount != nil && *amount > 0 && !math.IsInf(*amount, 0) && !math.IsNaN(*amount) && (amountShown(*amount, raw) || thousandsRaw.MatchString(raw) && amountShown(*amount/1000, raw))
}

func setPrices(findings *detect.Findings, prices []price) {
	evidence := make([]model.Proof, 0, len(prices))
	for _, candidate := range prices {
		evidence = append(evidence, model.Proof{URL: candidate.url, Snippet: truncate(candidate.raw, 300), Rule: "llm.pricing_amount", Matched: truncate(candidate.raw, 120)})
	}
	findings.Replace(detect.Finding{Attribute: "has_pricing_with_amounts", Value: true, Confidence: model.ConfidenceMedium, Method: model.MethodLLM, Evidence: evidence})
	pool := recurring(prices)
	var lowest, highest *price
	for i := range pool {
		candidate := &pool[i]
		if lowest == nil || candidate.amount < lowest.amount {
			lowest = candidate
		}
		if highest == nil || candidate.amount > highest.amount {
			highest = candidate
		}
	}
	if setter := priceSetter(findings, "lowest", lowest); setter != nil {
		setter("lowest_price_amount", lowest.amount)
	}
	if setter := priceSetter(findings, "highest", highest); setter != nil {
		setter("highest_price_amount", highest.amount)
	}
}

func amountShown(amount float64, raw string) bool {
	digits := strings.NewReplacer(",", "", " ", "", "\u00a0", "").Replace(raw)
	return strings.Contains(digits, strconv.FormatFloat(amount, 'f', -1, 64))
}

func normalizePrice(entry plan, raw string, url string) price {
	result := price{amount: *entry.Amount, raw: raw, url: url}
	if thousandsRaw.MatchString(raw) && result.amount < 1000 {
		result.amount *= 1000
	}
	if entry.Currency != nil {
		result.currency = strings.ToUpper(strings.TrimSpace(*entry.Currency))
	}
	if entry.BillingPeriod != nil {
		result.period = *entry.BillingPeriod
	}
	if result.period == periodYear {
		result.amount = math.Round(result.amount/12*100) / 100
		result.period = periodMonth
		result.derived = true
	}
	return result
}

func dominantCurrency(prices []price) []price {
	counts := map[string]int{}
	best := prices[0].currency
	for _, candidate := range prices {
		counts[candidate.currency]++
		if counts[candidate.currency] > counts[best] {
			best = candidate.currency
		}
	}
	var kept []price
	for _, candidate := range prices {
		if candidate.currency == best {
			kept = append(kept, candidate)
		}
	}
	return kept
}

func hasRecurringPlan(prices []price) bool {
	return slices.ContainsFunc(prices, func(candidate price) bool { return candidate.period == periodMonth })
}

func recurring(prices []price) []price {
	var kept []price
	for _, candidate := range prices {
		if candidate.period == periodMonth {
			kept = append(kept, candidate)
		}
	}
	if len(kept) == 0 {
		return prices
	}
	return kept
}

func priceSetter(findings *detect.Findings, prefix string, chosen *price) func(string, any) {
	if chosen == nil {
		return nil
	}
	snippet := chosen.raw
	if chosen.derived {
		snippet += " (annual price / 12)"
	}
	evidence := []model.Proof{{URL: chosen.url, Snippet: truncate(snippet, 300), Rule: "llm." + prefix + "_price", Matched: truncate(chosen.raw, 120)}}
	return func(attribute string, value any) {
		findings.Replace(detect.Finding{Attribute: attribute, Value: value, Confidence: model.ConfidenceMedium, Method: model.MethodLLM, Evidence: evidence})
	}
}
