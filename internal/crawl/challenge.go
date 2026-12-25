package crawl

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

type wafBlock struct {
	vendor  string
	pattern textmatch.Pattern
	status  []int
}

var wafBlocks = []wafBlock{
	{vendor: "cloudflare", pattern: textmatch.MustCompile(`attention required!? \| cloudflare|attention required.{0,200}cloudflare`), status: []int{403, 406, 429, 503}},
	{vendor: "akamai", pattern: textmatch.MustCompile(`access denied.{0,400}reference #\s?\d+\.[0-9a-f]+\.\d+`), status: []int{403, 406, 429, 503}},
	{vendor: "imperva", pattern: textmatch.MustCompile(`request unsuccessful\. incapsula incident id|incapsula incident id`), status: []int{403, 406, 429, 503}},
	{vendor: "sucuri", pattern: textmatch.MustCompile(`access denied - sucuri website firewall|sucuri website firewall - access denied`), status: []int{403, 406, 429, 503}},
	{vendor: "aws_waf", pattern: textmatch.MustCompile(`\brequest blocked\b`), status: []int{403}},
}

type captchaSignal struct {
	vendor  string
	markers []string
}

var captchas = []captchaSignal{
	{vendor: "turnstile", markers: antibotHTMLMarkers("turnstile")},
	{vendor: "hcaptcha", markers: []string{"hcaptcha.com/1/api.js", "js.hcaptcha.com", "h-captcha", "hcaptcha.com"}},
	{vendor: "recaptcha_enterprise", markers: []string{"recaptcha/enterprise.js", "grecaptcha.enterprise"}},
	{vendor: "recaptcha_v3", markers: []string{"grecaptcha.execute"}},
	{vendor: "recaptcha_v2", markers: []string{"g-recaptcha", "recaptcha/api.js", "recaptcha/api2", "www.google.com/recaptcha", "www.recaptcha.net/recaptcha"}},
}

var recaptchaRender = regexp.MustCompile(`recaptcha/(?:api|enterprise)\.js\?[^"'\s]*render=([a-z0-9_-]+)`)

type challengeResult struct {
	found  bool
	vendor string
	state  string
	detail string
}

type challengePage struct {
	doc        fetch.Document
	page       parsed
	title      string
	body       string
	captcha    string
	signatures []signal
}

func lowerHTML(doc fetch.Document) string {
	raw := doc.HTML
	if len(raw) > 1_000_000 {
		raw = raw[:1_000_000]
	}
	return asciiLower(raw)
}

func asciiLower(value string) string {
	hasUpper := false
	for i := 0; i < len(value); i++ {
		if value[i] >= 'A' && value[i] <= 'Z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		return value
	}
	buf := make([]byte, len(value))
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		buf[i] = b
	}
	return string(buf)
}

func challenge(doc fetch.Document, page parsed) challengeResult {
	if doc.StatusCode == 0 && doc.HTML == "" {
		return challengeResult{}
	}
	if result, ok := declaredChallenge(doc); ok {
		return result
	}
	title := strings.ToLower(page.title)
	if strings.HasPrefix(title, "just a moment") {
		return challengeResult{found: true, vendor: "cloudflare", state: "captcha", detail: "title " + page.title}
	}
	if block, detail, ok := matchWAFBlock(doc.StatusCode, title+" "+strings.ToLower(page.text)); ok {
		return challengeResult{found: true, vendor: block, state: "waf_block", detail: detail}
	}
	body := lowerHTML(doc)
	return bodyChallenge(challengePage{doc: doc, page: page, title: title, body: body, captcha: identifyCaptcha(body), signatures: antibotSignaturesWithBody(doc, body)})
}

func declaredChallenge(doc fetch.Document) (challengeResult, bool) {
	if doc.Challenge != nil {
		return challengeResult{found: true, vendor: string(doc.Challenge.Vendor), state: "captcha", detail: "browser reported " + string(doc.Challenge.Vendor) + " challenge"}, true
	}
	for _, header := range fetch.ChallengeHeaders() {
		if value := fetch.HeaderValue(doc.Headers, header.Name); value != "" && strings.Contains(strings.ToLower(value), header.Value) {
			return challengeResult{found: true, vendor: header.Vendor, state: "captcha", detail: "header " + header.Name + ": " + value}, true
		}
	}
	return challengeResult{}, false
}

func bodyChallenge(c challengePage) challengeResult {
	status := c.doc.StatusCode
	blockedStatus := status == 403 || status == 429 || status == 503
	switch {
	case blockedStatus && (len(c.signatures) > 0 || c.captcha != "" || fetch.ChallengeTitle(c.title)):
		return statusChallenge(c)
	case c.captcha != "" && interstitial(c.page):
		return captchaInterstitial(c)
	case fetch.ChallengeTitle(c.title) && c.page.words < 150 && (len(c.signatures) > 0 || c.captcha != ""):
		return titleChallenge(c)
	}
	if verdict := c.doc.Classification(); verdict.Kind == fetch.Blocked && !strings.HasPrefix(verdict.Reason, "HTTP ") && c.page.words < 300 {
		return challengeResult{found: true, vendor: verdict.Vendor, state: "waf_block", detail: verdict.Reason}
	}
	return challengeResult{}
}

func statusChallenge(c challengePage) challengeResult {
	vendor := ""
	detail := "HTTP " + strconv.Itoa(c.doc.StatusCode) + " challenge body"
	if len(c.signatures) > 0 {
		vendor = c.signatures[0].vendor
		detail += ", " + c.signatures[0].detail
	} else if c.captcha != "" {
		vendor = c.captcha
	}
	return challengeResult{found: true, vendor: vendor, state: "waf_block", detail: detail}
}

func captchaInterstitial(c challengePage) challengeResult {
	vendor := c.captcha
	for _, candidate := range c.signatures {
		if candidate.vendor != "turnstile" && candidate.vendor != "cloudflare" {
			vendor = candidate.vendor
			break
		}
	}
	if vendor == "turnstile" && hasVendor(c.signatures, "cloudflare") && fetch.ChallengeTitle(c.title) {
		vendor = "cloudflare"
	}
	return challengeResult{found: true, vendor: vendor, state: "captcha", detail: c.captcha + " interstitial"}
}

func titleChallenge(c challengePage) challengeResult {
	vendor := c.captcha
	if len(c.signatures) > 0 {
		vendor = c.signatures[0].vendor
	}
	return challengeResult{found: true, vendor: vendor, state: "captcha", detail: "title " + c.page.title}
}

func matchWAFBlock(status int, text string) (string, string, bool) {
	folded := ""
	for _, block := range wafBlocks {
		if !slices.Contains(block.status, status) {
			continue
		}
		if folded == "" {
			folded = textmatch.Fold(text)
		}
		if match := findMatch(block.pattern, text, folded); match != "" {
			return block.vendor, "HTTP " + strconv.Itoa(status) + " " + match, true
		}
	}
	return "", "", false
}

func antibotHTMLMarkers(vendor string) []string {
	var markers []string
	for _, candidate := range fetch.AntiBotSignals() {
		if candidate.Vendor == vendor {
			markers = append(markers, candidate.HTML...)
		}
	}
	return markers
}

func hasVendor(signals []signal, vendor string) bool {
	return slices.ContainsFunc(signals, func(candidate signal) bool { return candidate.vendor == vendor })
}

func identifyCaptcha(body string) string {
	for _, candidate := range captchas {
		for _, marker := range candidate.markers {
			if strings.Contains(body, marker) {
				return captchaVendor(candidate.vendor, body)
			}
		}
	}
	return ""
}

func captchaVendor(vendor, body string) string {
	if vendor != "recaptcha_v2" {
		return vendor
	}
	if match := recaptchaRender.FindStringSubmatch(body); match != nil && match[1] != "explicit" && match[1] != "onload" {
		return "recaptcha_v3"
	}
	return vendor
}

func interstitial(page parsed) bool {
	if page.words >= 150 {
		return false
	}
	return page.doc.Find("a[href]").Length() < 5
}
