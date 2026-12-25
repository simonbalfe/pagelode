package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	subscriptionText = gated(wordsExpression("subscribe & save", "subscribe and save", "subscribe + save", "subscribe & get", "subscription box"))
	subscriptionApps = []vendorNeedles{
		{"Recharge", []string{"rechargepayments.com", "rechargecdn.com", "rechargeapps.com", "rc_container", "recharge-subscription"}},
		{"Skio", []string{"skio.com", "skio-plan-picker"}},
		{"Loop", []string{"loopsubscriptions.com", "loop-subscriptions", "loopwork.co"}},
		{"Ordergroove", []string{"ordergroove.com", "og-offer"}},
		{"Bold Subscriptions", []string{"sub.boldapps.net", "bold-subscriptions", "boldsubscriptions"}},
		{"Smartrr", []string{"smartrr.com", "smartrr-"}},
	}
)

func pricingText(page model.Page, findings *Findings) {
	url := pageURL(page)
	text := pageText(page)
	if planPlaceholder.MatchString(text) {
		return
	}
	var proofs []model.Proof
	seen := map[string]bool{}
	for _, match := range pricesIn(text) {
		if match.High <= 0 || match.Period != "month" && match.Period != "year" || seen[match.Raw] {
			continue
		}
		seen[match.Raw] = true
		proofs = append(proofs, proof("pricing.recurring_price_text", url, snippet(text, match.Start, match.End), match.Raw))
	}
	if len(proofs) >= 2 {
		setTrue(findings, "has_subscriptions", model.ConfidenceMedium, model.MethodText, proofs[:min(len(proofs), 5)]...)
	}
}

func subscriptionSignals(snapshot model.Snapshot, findings *Findings) {
	for _, page := range contentPages(snapshot) {
		url := pageURL(page)
		list := assets(page)
		for _, vendor := range subscriptionApps {
			if item, ok := assetMatch(list, vendor.Needles...); ok {
				setTrue(findings, "has_subscriptions", model.ConfidenceHigh, item.method(), proof("pricing.subscription_app", url, vendor.Name+": "+item.Value, item.Value))
			}
		}
		if hit, ok := findWhereFolded(pageText(page), foldedPageText(page), subscriptionText, outsideImageText); ok {
			setTrue(findings, "has_subscriptions", model.ConfidenceMedium, model.MethodText, hitProof("pricing.subscription_text", url, hit))
		}
	}
}

func outsideImageText(text string, start int, _ int) bool {
	opened := strings.LastIndex(text[:start], "[img:")
	return opened < 0 || strings.Contains(text[opened:start], "]")
}
