package crawl

import (
	"strings"
	"testing"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

func pricingPage(body string) fetched {
	filler := strings.Repeat("Plans for teams of every size with support and onboarding included. ", 12)
	return htmlFetched("<html><body><main>" + filler + body + "</main></body></html>")
}

func htmlFetched(html string) fetched {
	return fetched{doc: fetch.Document{StatusCode: 200, Type: fetch.ContentHTML, HTML: html}, page: parse(html)}
}

func TestPricingNeedsRender(t *testing.T) {
	cases := []struct {
		name string
		page fetched
		want bool
	}{
		{"static prices", pricingPage(`<div>Starter $19 per month</div><div>Pro $49 per month</div>`), false},
		{"no prices", pricingPage(`<div>Contact us for a quote</div>`), true},
		{"thin", htmlFetched("<p>Pro $49</p>"), true},
		{"toggle buttons", pricingPage(`<button>Monthly</button><button>Annually</button><div>Pro $49</div>`), true},
		{"switch with labels", pricingPage(`<span>Monthly</span><input type="checkbox"><span>Yearly</span><div>Pro $49</div>`), true},
		{"period words without control", pricingPage(`<span>Monthly</span><span>Yearly</span><div>Pro $49</div>`), false},
		{"empty mount", pricingPage(`<div>Pro $49</div><div id="root"></div>`), true},
		{"failed fetch", fetched{}, true},
	}
	for _, current := range cases {
		if got := pricingNeedsRender(current.page); got != current.want {
			t.Errorf("%s: pricingNeedsRender = %v, want %v", current.name, got, current.want)
		}
	}
}
