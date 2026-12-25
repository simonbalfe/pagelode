package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var cryptoKeywords = []string{
	"crypto",
	"cryptocurrency",
	"cryptocurrencies",
	"blockchain",
	"bitcoin",
	"ethereum",
	"web3",
	"defi",
	"nft",
	"nfts",
	"token sale",
	"stablecoin",
	"stablecoins",
	"crypto mining",
	"crypto atm",
}

var cryptoPatterns = func() map[string]*regexp.Regexp {
	patterns := make(map[string]*regexp.Regexp, len(cryptoKeywords))
	for _, keyword := range cryptoKeywords {
		patterns[keyword] = regexp.MustCompile(`\b` + strings.ReplaceAll(regexp.QuoteMeta(keyword), " ", `\s+`) + `\b`)
	}
	return patterns
}()

func MentionsCrypto(text string) bool {
	text = strings.ToLower(text)
	for _, keyword := range cryptoKeywords {
		if cryptoPatterns[keyword].MatchString(text) {
			return true
		}
	}
	return false
}

type CryptoScan struct {
	Counts map[string]int
	Total  int
	URLs   []string
}

func ScanCrypto(snapshot model.Snapshot) CryptoScan {
	scan := CryptoScan{Counts: map[string]int{}}
	seen := map[string]bool{}
	for _, page := range sitePages(snapshot, append([]string{model.PageHome}, model.PageTypes...)...) {
		url := pageURL(page)
		if seen[url] || page.Markdown == "" {
			continue
		}
		seen[url] = true
		scan.URLs = append(scan.URLs, url)
		scan.count(markdownLink.ReplaceAllString(pageText(page), "$1"))
	}
	return scan
}

func (scan *CryptoScan) count(text string) {
	for _, keyword := range cryptoKeywords {
		if hits := len(cryptoPatterns[keyword].FindAllStringIndex(text, -1)); hits > 0 {
			scan.Counts[keyword] += hits
			scan.Total += hits
		}
	}
}

func detectCryptoPrefilter(snapshot model.Snapshot, findings *Findings) {
	scan := ScanCrypto(snapshot)
	if len(scan.URLs) == 0 || scan.Total > 0 {
		return
	}
	proofs := make([]model.Proof, len(scan.URLs))
	for i, url := range scan.URLs {
		proofs[i] = proof("crypto.keyword_prefilter", url, "0 crypto keyword hits", "")
	}
	findings.Set(Finding{Attribute: AttrMainlyCrypto, Value: false, Confidence: model.ConfidenceMedium, Method: model.MethodCode, Evidence: proofs})
}
