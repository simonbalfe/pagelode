package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	pricingAttributes = []string{"has_pricing_with_amounts", "has_subscriptions"}
	variantPeriods    = map[string]string{"monthly": "month", "annual": "year"}
)

func detectPricing(snapshot model.Snapshot, findings *Findings) {
	pages := sitePages(snapshot, model.PagePricing)
	if len(pages) == 0 {
		if attemptedPages(snapshot, model.PagePricing) {
			findings.unknownAll("pricing_page_not_fetched", pricingAttributes...)
		}
		subscriptionSignals(snapshot, findings)
		return
	}
	var monthly, other []planCard
	for _, page := range pages {
		pageMonthly, pageOther := pageCards(page)
		monthly, other = append(monthly, pageMonthly...), append(other, pageOther...)
	}
	for _, page := range pages {
		pricingText(page, findings)
	}
	all := append(append([]planCard{}, monthly...), other...)
	cardFlags(all, findings)
	amountCards := monthly
	if !hasAmounts(amountCards) {
		amountCards = all
	}
	setAmounts(amountCards, findings)
	subscriptionSignals(snapshot, findings)
}

func pageCards(page model.Page) ([]planCard, []planCard) {
	var monthly, other []planCard
	url := pageURL(page)
	sources := page.Variants
	if len(sources) == 0 {
		sources = []model.Variant{{HTML: page.HTML}}
	}
	for _, source := range sources {
		kind := variantKind(source.Label)
		for _, card := range planCards(source.HTML) {
			card.Source, card.Label = url, source.Label
			if card.Price != nil && card.Price.Period == "" && kind != "" {
				card.Price.Period = variantPeriods[kind]
				card.applyPeriod()
			}
			if kind == "monthly" {
				monthly = append(monthly, card)
			} else {
				other = append(other, card)
			}
		}
	}
	return monthly, other
}

func variantKind(label string) string {
	label = strings.ToLower(label)
	switch {
	case strings.Contains(label, "month"):
		return "monthly"
	case strings.Contains(label, "year"), strings.Contains(label, "annual"):
		return "annual"
	}
	return ""
}
