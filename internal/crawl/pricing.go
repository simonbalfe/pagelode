package crawl

import (
	"context"
	"regexp"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

var (
	monthlyLabel = regexp.MustCompile(`(?i)\b(monthly|per month|billed monthly)\b|^months?$`)
	annualLabel  = regexp.MustCompile(`(?i)\b(annual|annually|yearly|per year|billed yearly|billed annually)\b|^years?$`)
)

const toggleSwitches = `[role="switch"], input[type="checkbox"], input[type="radio"], [class*="toggle"], [class*="switch"]`

const toggleControls = `button, label, [role="tab"], [role="button"], [role="switch"], [role="radio"], [role="checkbox"], [role="option"], [aria-pressed], [aria-checked]`

func (r *run) fetchPricing(ctx context.Context, target string, optional bool) fetched {
	options := r.crawler.options
	var plain fetched
	if options.PricingAuto || options.NoRender {
		plain = r.plain(ctx, target, optional)
		if !pricingNeedsRender(plain) || plain.ok() && plain.doc.StatusCode >= 400 && !plain.checked.found {
			return plain
		}
		if options.NoRender {
			r.site.RenderSkipped = true
			return plain
		}
	}
	rendered := r.renderedPricing(ctx, target, optional)
	if !rendered.ok() && plain.ok() {
		return plain
	}
	if rendered.ok() && plain.ok() && plain.doc.Type == fetch.ContentHTML {
		rendered.raw = plain.doc.HTML
	}
	return rendered
}

func (r *run) renderedPricing(ctx context.Context, target string, optional bool) fetched {
	if r.crawler.toggler != nil {
		if toggled := r.toggled(ctx, target, optional); toggled.ok() {
			return toggled
		}
	}
	return r.rendered(ctx, target, optional)
}

func pricingNeedsRender(f fetched) bool {
	if !f.ok() || f.doc.StatusCode >= 400 || f.doc.Type != fetch.ContentHTML && f.doc.Type != "" || len(f.doc.HTML) > maxHTMLBytes {
		return true
	}
	p := f.page
	if p.words < 100 || len(detect.PricingTextAmounts(p.text)) == 0 {
		return true
	}
	if emptyMount(p.doc) != "" {
		return true
	}
	if periodLabels(p.doc.Find(toggleControls)) {
		return true
	}
	if p.doc.Find(toggleSwitches).Length() == 0 {
		return false
	}
	return periodLabels(p.doc.Find("span, div, p, label, strong, b, small, li").FilterFunction(func(_ int, selection *goquery.Selection) bool {
		return selection.Children().Length() == 0
	}))
}

func periodLabels(selection *goquery.Selection) bool {
	monthly, annual := false, false
	selection.EachWithBreak(func(_ int, current *goquery.Selection) bool {
		label := collapse(current.Text())
		if label != "" && len(label) <= 60 {
			monthly = monthly || monthlyLabel.MatchString(label)
			annual = annual || annualLabel.MatchString(label)
		}
		return !(monthly && annual)
	})
	return monthly && annual
}
