package detect

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

const pricingCards = `<html><body><main>
<h1>Pricing</h1>
<div class="plans">
  <div class="plan card"><h3>Free</h3><div class="price"><span>$</span><span>0</span>/mo</div><a href="/signup">Get started</a><p>Free forever for individuals</p></div>
  <div class="plan card"><h3>Pro</h3><div class="price"><s>$39</s> <span>$</span><span>29</span><span>/user/month</span></div><button>Start trial</button></div>
  <div class="plan card featured"><h3>Business</h3><div class="price">$99 per month</div><p>Save $240 per year</p><button>Buy</button></div>
  <div class="plan card"><h3>Enterprise</h3><div class="price">Custom</div><a href="/contact">Contact sales</a></div>
</div>
<section><h2>Frequently asked questions</h2>
  <div class="q"><h4>Do you offer discounts?</h4><p>Nonprofits pay $5 per month.</p><a href="#">More</a></div>
  <div class="q"><h4>Is there a minimum?</h4><p>Yes, $1 per month.</p><a href="#">More</a></div>
</section>
</main></body></html>`

const annualCards = `<html><body>
<div class="grid">
  <div class="tier"><h2>Starter</h2><p>$120 / year</p><a href="/buy">Buy</a></div>
  <div class="tier"><h2>Growth</h2><p>$480 / year</p><a href="/buy">Buy</a></div>
</div></body></html>`

func pricingSnapshot(t *testing.T, pricing model.Page) model.Snapshot {
	home := model.Page{PageID: "home", CrawlID: t.Name(), PageType: model.PageHome, HTTPStatus: 200, FinalURL: "https://example.com/"}
	pricing.PageID, pricing.CrawlID, pricing.PageType, pricing.HTTPStatus, pricing.FinalURL = "pricing", t.Name(), model.PagePricing, 200, "https://example.com/pricing"
	return model.Snapshot{Site: model.Site{CrawlID: t.Name()}, Pages: []model.Page{home, pricing}}
}

func value(t *testing.T, findings *Findings, attribute string) any {
	t.Helper()
	finding, ok := findings.Get(attribute)
	if !ok {
		return nil
	}
	return finding.Value
}

func TestPricingCards(t *testing.T) {
	findings := NewFindings()
	detectPricing(pricingSnapshot(t, model.Page{HTML: pricingCards, Markdown: "# Pricing\nFree forever for individuals\n$29/user/month"}), findings)
	cases := map[string]any{
		"has_pricing_with_amounts": true,
		"lowest_price_amount":      29.0,
		"highest_price_amount":     99.0,
		"has_subscriptions":        true,
	}
	for attribute, want := range cases {
		if got := value(t, findings, attribute); got != want {
			t.Errorf("%s = %v, want %v", attribute, got, want)
		}
	}
}

func TestPricingToggleVariants(t *testing.T) {
	monthly := `<html><body><div class="g"><div class="c"><h3>Basic</h3><span>$15/mo</span><a>Go</a></div><div class="c"><h3>Team</h3><span>$45/mo</span><a>Go</a></div></div></body></html>`
	annual := `<html><body><div class="g"><div class="c"><h3>Basic</h3><span>$12/mo billed annually</span><a>Go</a></div><div class="c"><h3>Team</h3><span>$36/mo billed annually</span><a>Go</a></div></div></body></html>`
	findings := NewFindings()
	page := model.Page{HTML: annual, Variants: []model.Variant{{Label: "annual", HTML: annual}, {Label: "monthly", HTML: monthly}}}
	detectPricing(pricingSnapshot(t, page), findings)
	if got := value(t, findings, "lowest_price_amount"); got != 15.0 {
		t.Errorf("lowest = %v, want 15", got)
	}
	if got := value(t, findings, "highest_price_amount"); got != 45.0 {
		t.Errorf("highest = %v, want 45", got)
	}
}

func TestPricingAnnualOnlyDerived(t *testing.T) {
	findings := NewFindings()
	detectPricing(pricingSnapshot(t, model.Page{HTML: annualCards}), findings)
	finding, ok := findings.Get("lowest_price_amount")
	if !ok || finding.Value != 10.0 || finding.Confidence != model.ConfidenceMedium {
		t.Fatalf("lowest = %+v", finding)
	}
	if got := value(t, findings, "highest_price_amount"); got != 40.0 {
		t.Errorf("highest = %v, want 40", got)
	}
}

func TestPricingTextAmounts(t *testing.T) {
	got := PricingTextAmounts("Starting at $1,200 or 49 € or USD 15.50 per seat")
	want := []string{"$1,200", "49 €", "USD 15.50"}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %q want %q", got[i], want[i])
		}
	}
}
