package llm

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	subscriptionClearable = []string{"pricing.plan_card_recurring_price", "pricing.recurring_price_text", "pricing.subscription_text"}
	recurringCue          = regexp.MustCompile(`(?i)/\s?(?:mo|mth|month|yr|year)\b|\bper\s+(?:month|year|annum)\b|\ba\s+(?:month|year)\b|\bmonthly\b|\byearly\b|\bannual(?:ly)?\b|\bsubscri(?:be|bers?|ptions?)\b|\babonnement|\babo\b|månedlig|\bmensual|\bmensuel|\bmonatlich|\bmth\b|\bmembership\b|\brecurring\b`)
	priceFigure           = regexp.MustCompile(`(?i)(?:\p{Sc}|\b(?:usd|eur|gbp|cad|aud|nzd|chf|nok|sek|dkk|kr|pln|czk|inr|brl|zar|mxn|sgd|aed)\b)\s?\d|\d\s?(?:\p{Sc}|,-|\b(?:usd|eur|gbp|cad|aud|nzd|chf|nok|sek|dkk|kr|pln|czk|inr|brl|zar|mxn|sgd|aed)\b)`)
)

const maxSubscriptionLines = 6

var subscriptionsDecision = decision{
	key:      keySubscriptions,
	question: "Does the company itself sell something billed on a recurring subscription: a monthly or yearly plan, membership, subscription box or recurring service fee paid to the company? Answer false for: rent, mortgage or loan payments; financing, instalments or payment plans for a one-off purchase, fee or case; deposits and one-off prices; maintenance or support agreements attached to a one-off product or project; donations, monthly giving and sponsorships; utility bills and service charges (electricity, water, gas); subscriptions sold by another company that the site reviews, compares or recommends; free newsletters, email subscriptions or a subscription given as a free benefit; a heading or slogan that only mentions subscriptions or monthly payments. answer is true or false; quote is the snippet text that shows the recurring billing.",
	budget:   500,
	gather:   flagGather(keySubscriptions, subscriptionClearable, func(proof model.Proof) snippet { return snippet{url: proof.URL, text: proof.Snippet} }, subscriptionSnippets),
	schema:   flagSchema(),
}

func subscriptionSnippets(snapshot model.Snapshot) []snippet {
	priced, plain := recurringLines(snapshot)
	all := append(priced, plain...)
	return all[:min(len(all), maxSubscriptionLines)]
}

func recurringLines(snapshot model.Snapshot) ([]snippet, []snippet) {
	var priced, plain []snippet
	pages := pagesFor(snapshot, map[string]int{model.PagePricing: 2, model.PageProducts: 3}, model.PagePricing, model.PageHome, model.PageProducts)
	for _, page := range pages {
		if detect.PlaceholderText(page.Markdown) {
			continue
		}
		for _, line := range contentLines(bodyMarkdown(page)) {
			location := recurringCue.FindStringIndex(line)
			if location == nil {
				continue
			}
			entry := snippet{url: pageURL(page), text: around(line, location[0], location[1], snippetContext)}
			if priceFigure.MatchString(entry.text) {
				priced = append(priced, entry)
			} else {
				plain = append(plain, entry)
			}
		}
	}
	return priced, plain
}
