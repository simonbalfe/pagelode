package llm

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxProductPages   = 5
	maxCaseStudyPages = 2
	minPageBudget     = 1000
	unverifiedSnippet = "unverified llm quote: "
)

type section struct {
	url  string
	text string
}

type bundle struct {
	content  string
	home     string
	sections []section
}

type bundlePage struct {
	page   model.Page
	header string
	text   string
}

type ruleSignals struct {
	IsShopify             any            `json:"is_shopify"`
	IsWooCommerce         any            `json:"is_woocommerce"`
	LoginURL              any            `json:"login_url"`
	HasSubscriptions      any            `json:"has_subscriptions"`
	HasPricingWithAmounts any            `json:"has_pricing_with_amounts"`
	OffersDemo            any            `json:"offers_demo"`
	IndustryLabels        any            `json:"industries_of_customers_raw_labels"`
	AIKeywordCounts       map[string]int `json:"ai_keyword_counts"`
	CryptoKeywordCounts   map[string]int `json:"crypto_keyword_counts"`
	RegionHints           any            `json:"icp_regions_hints"`
}

func signal(findings *detect.Findings, attribute string) any {
	finding, ok := findings.Get(attribute)
	if !ok {
		return nil
	}
	return finding.Value
}

func buildBundle(snapshot model.Snapshot, findings *detect.Findings, scan detect.AIScan, budget int, withIntegrations bool) (bundle, error) {
	home, _ := homePage(snapshot)
	tail, err := bundleTail(snapshot, findings, scan)
	if err != nil {
		return bundle{}, err
	}
	pages := dropRepeatedLines(bundlePages(snapshot, home, withIntegrations))
	fitPages(pages, budget, len(tail))
	var content strings.Builder
	result := bundle{home: pageURL(home)}
	for _, entry := range pages {
		if entry.text == "" {
			continue
		}
		content.WriteString(entry.header)
		content.WriteString(entry.text)
		content.WriteString("\n\n")
		result.sections = append(result.sections, section{url: pageURL(entry.page), text: collapse(entry.text)})
	}
	content.WriteString(tail)
	result.content = content.String()
	return result, nil
}

func bundlePages(snapshot model.Snapshot, home model.Page, withIntegrations bool) []bundlePage {
	var pages []bundlePage
	seen := map[string]bool{}
	include := func(label string, candidates []model.Page) {
		for _, page := range candidates {
			url := pageURL(page)
			if seen[url] {
				continue
			}
			seen[url] = true
			pages = append(pages, bundlePage{page: page, header: fmt.Sprintf("## Page: %s (%s)\n", label, url), text: cleanMarkdown(page.Markdown)})
		}
	}
	include(model.PageHome, []model.Page{home})
	include(model.PageAbout, pagesOf(snapshot, model.PageAbout, 1))
	include(model.PageProducts, pagesOf(snapshot, model.PageProducts, maxProductPages))
	include(model.PagePricing, pagesOf(snapshot, model.PagePricing, 1))
	include(model.PageIndustries, pagesOf(snapshot, model.PageIndustries, 0))
	include(model.PageCaseStudies, pagesOf(snapshot, model.PageCaseStudies, maxCaseStudyPages))
	if withIntegrations {
		include(model.PageIntegrations, extractionPages(snapshot, model.PageIntegrations))
	}
	return pages
}

func fitPages(pages []bundlePage, budget int, tailLength int) {
	total, overhead := 0, tailLength
	for _, entry := range pages {
		total += len(entry.text)
		overhead += len(entry.header) + 2
	}
	available := max(budget-overhead, minPageBudget)
	if total <= available {
		return
	}
	for i := range pages {
		pages[i].text = keepRelevant(pages[i].text, len(pages[i].text)*available/total)
	}
}

func bundleTail(snapshot model.Snapshot, findings *detect.Findings, scan detect.AIScan) (string, error) {
	signals, err := json.Marshal(ruleSignals{
		IsShopify:             signal(findings, "is_shopify"),
		IsWooCommerce:         signal(findings, "is_woocommerce"),
		LoginURL:              signal(findings, "login_url"),
		HasSubscriptions:      signal(findings, "has_subscriptions"),
		HasPricingWithAmounts: signal(findings, "has_pricing_with_amounts"),
		OffersDemo:            signal(findings, "offers_demo"),
		IndustryLabels:        signal(findings, detect.FindingIndustryLabels),
		AIKeywordCounts:       scan.Counts,
		CryptoKeywordCounts:   detect.ScanCrypto(snapshot).Counts,
		RegionHints:           signal(findings, detect.FindingRegionSignals),
	})
	if err != nil {
		return "", fmt.Errorf("llm: encode rule signals: %w", err)
	}
	var tail strings.Builder
	if titles := caseStudyTitles(snapshot); len(titles) > 0 {
		tail.WriteString("## Case study titles\n")
		for _, title := range titles {
			tail.WriteString("- " + title + "\n")
		}
		tail.WriteString("\n")
	}
	tail.WriteString("## Rule signals (JSON)\n")
	tail.Write(signals)
	tail.WriteString("\n")
	return tail.String(), nil
}

func (b bundle) verify(attribute string, quotes []string) []model.Proof {
	normalized := collapse(b.content)
	var proofs []model.Proof
	seen := map[string]bool{}
	for _, raw := range quotes {
		quote := collapse(raw)
		if quote == "" || seen[quote] || !strings.Contains(normalized, quote) {
			continue
		}
		seen[quote] = true
		url := b.home
		for _, section := range b.sections {
			if strings.Contains(section.text, quote) {
				url = section.url
				break
			}
		}
		proofs = append(proofs, model.Proof{URL: url, Snippet: truncate(quote, 300), Rule: "llm." + attribute, Matched: truncate(quote, 120)})
	}
	return proofs
}

func (b bundle) unverified(attribute string, quotes []string) []model.Proof {
	for _, raw := range quotes {
		if quote := collapse(raw); quote != "" {
			return []model.Proof{{URL: b.home, Snippet: truncate(unverifiedSnippet+quote, 300), Rule: "llm." + attribute + "_unverified"}}
		}
	}
	return []model.Proof{{URL: b.home, Snippet: "llm classification without a supporting quote", Rule: "llm." + attribute + "_unverified"}}
}

func (b bundle) source(attribute string, raw string) (model.Proof, bool) {
	words := collapse(raw)
	if words == "" {
		return model.Proof{}, false
	}
	if !strings.Contains(strings.ToLower(collapse(b.content)), strings.ToLower(words)) {
		return model.Proof{}, false
	}
	url := b.home
	for _, section := range b.sections {
		if strings.Contains(strings.ToLower(section.text), strings.ToLower(words)) {
			url = section.url
			break
		}
	}
	return model.Proof{URL: url, Snippet: truncate(words, 300), Rule: "llm." + attribute, Matched: truncate(words, 120)}, true
}
