package detect

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nyaruka/phonenumbers"
	"github.com/simonbalfe/pagelode/internal/model"
)

const FindingRegionSignals = "region_signals"

var (
	currencySymbols = regexp.MustCompile(`[£€₹¥₩₪₺₽]|\$\s?\d`)
	currencyCodes   = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?P<word>usd|gbp|eur|cad|aud|nzd|chf|sek|nok|dkk|inr|jpy|cny|brl|mxn|zar|aed|sar|sgd|hkd|krw|pln)(?:$|[^\pL\pN])`)
)

type RegionSignals struct {
	DomainTLD     string         `json:"domain_tld"`
	DomainCountry string         `json:"domain_country,omitempty"`
	SiteLanguages any            `json:"site_languages"`
	Hreflang      []string       `json:"hreflang"`
	Currencies    map[string]int `json:"currencies"`
	PhoneCountry  string         `json:"phone_country,omitempty"`
}

func detectRegionSignals(snapshot model.Snapshot, findings *Findings) {
	signals := RegionSignals{
		DomainTLD:     domainTLD(snapshot),
		DomainCountry: domainRegion(snapshot),
		Hreflang:      homeHreflang(snapshot),
		Currencies:    currencyMentions(snapshot),
		PhoneCountry:  phoneCountry(findings),
	}
	if finding, ok := findings.Get("site_languages"); ok {
		signals.SiteLanguages = finding.Value
	}
	findings.Set(Finding{Attribute: FindingRegionSignals, Value: signals, Confidence: model.ConfidenceMedium, Method: model.MethodCode})
}

func domainTLD(snapshot model.Snapshot) string {
	domain := snapshot.Site.FinalDomain
	if domain == "" {
		domain = hostOf(snapshot.Site.Website)
	}
	return strings.ToLower(domain[strings.LastIndex(domain, ".")+1:])
}

func homeHreflang(snapshot model.Snapshot) []string {
	var tags []string
	for _, page := range sitePages(snapshot, model.PageHome) {
		document(page).Find(`link[rel~="alternate"][hreflang]`).Each(func(_ int, selection *goquery.Selection) {
			tags = append(tags, strings.ToLower(strings.TrimSpace(selection.AttrOr("hreflang", ""))))
		})
	}
	return dedupeStrings(tags)
}

func currencyMentions(snapshot model.Snapshot) map[string]int {
	counts := map[string]int{}
	for _, page := range sitePages(snapshot, model.PageHome, model.PagePricing) {
		text := pageText(page)
		for _, symbol := range currencySymbols.FindAllString(text, -1) {
			if strings.HasPrefix(symbol, "$") {
				symbol = "$"
			}
			counts[symbol]++
		}
		for _, match := range currencyCodes.FindAllStringSubmatch(text, -1) {
			counts[strings.ToUpper(match[currencyCodes.SubexpIndex("word")])]++
		}
	}
	return counts
}

func phoneCountry(findings *Findings) string {
	finding, ok := findings.Get("hq_phone")
	if !ok {
		return ""
	}
	number, err := phonenumbers.Parse(fmt.Sprint(finding.Value), "")
	if err != nil {
		return ""
	}
	return fmt.Sprintf("+%d %s", number.GetCountryCode(), phonenumbers.GetRegionCodeForNumber(number))
}
