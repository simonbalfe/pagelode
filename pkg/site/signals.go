package site

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/tech"
)

type signal struct {
	vendor string
	detail string
}

type wafBlock struct {
	vendor  string
	pattern *regexp.Regexp
	status  []int
}

var wafBlocks = []wafBlock{
	{vendor: "cloudflare", pattern: regexp.MustCompile(`attention required!? \| cloudflare|attention required.{0,200}cloudflare`), status: []int{403, 406, 429, 503}},
	{vendor: "akamai", pattern: regexp.MustCompile(`access denied.{0,400}reference #\s?\d+\.[0-9a-f]+\.\d+`), status: []int{403, 406, 429, 503}},
	{vendor: "imperva", pattern: regexp.MustCompile(`request unsuccessful\. incapsula incident id|incapsula incident id`), status: []int{403, 406, 429, 503}},
	{vendor: "sucuri", pattern: regexp.MustCompile(`access denied - sucuri website firewall|sucuri website firewall - access denied`), status: []int{403, 406, 429, 503}},
	{vendor: "aws_waf", pattern: regexp.MustCompile(`\brequest blocked\b`), status: []int{403}},
}

var challengeTitle = regexp.MustCompile(`^just a moment|^attention required|^verify you are human|^are you a robot|^security check|^ddos-guard|^one more step|^please wait`)

func techInput(doc fetch.Document) tech.Input {
	input := tech.Input{URL: doc.FinalURL, HTML: doc.HTML, Headers: doc.Headers}
	for _, cookie := range doc.Session.Cookies {
		input.Cookies = append(input.Cookies, cookie.Name)
	}
	return input
}

func protection(doc fetch.Document) (cloudflare, antibot []signal, captcha string) {
	for _, finding := range tech.Protection(techInput(doc)) {
		switch finding.Category {
		case tech.CategoryCDN:
			if finding.Confidence == tech.ConfidenceHigh {
				cloudflare = append(cloudflare, signal{"cloudflare", finding.Evidence})
			}
		case tech.CategoryAntibot:
			antibot = append(antibot, signal{finding.Name, finding.Evidence})
		case tech.CategoryCaptcha:
			if captcha == "" {
				captcha = finding.Name
			}
		}
	}
	return cloudflare, antibot, captcha
}

type challengeResult struct {
	found  bool
	vendor string
	state  string
	detail string
}

func challenge(doc fetch.Document) challengeResult {
	if doc.StatusCode == 0 && doc.HTML == "" {
		return challengeResult{}
	}
	if doc.Challenge != nil {
		return challengeResult{found: true, vendor: string(doc.Challenge.Vendor), state: "captcha", detail: "browser reported " + string(doc.Challenge.Vendor) + " challenge"}
	}
	if value := header(doc.Headers, "cf-mitigated"); strings.Contains(strings.ToLower(value), "challenge") {
		return challengeResult{found: true, vendor: "cloudflare", state: "captcha", detail: "header cf-mitigated: " + value}
	}
	page := parse(doc.HTML)
	title := strings.ToLower(page.title)
	text := strings.ToLower(page.text)
	if strings.HasPrefix(title, "just a moment") {
		return challengeResult{found: true, vendor: "cloudflare", state: "captcha", detail: "title " + page.title}
	}
	if block, detail, ok := matchWAFBlock(doc.StatusCode, title+" "+text); ok {
		return challengeResult{found: true, vendor: block, state: "waf_block", detail: detail}
	}
	body := strings.ToLower(doc.HTML)
	_, signatures, captcha := protection(doc)
	blockedStatus := doc.StatusCode == 403 || doc.StatusCode == 429 || doc.StatusCode == 503
	if blockedStatus && (len(signatures) > 0 || captcha != "" || challengeTitle.MatchString(title)) {
		vendor := ""
		detail := "HTTP " + strconv.Itoa(doc.StatusCode) + " challenge body"
		if len(signatures) > 0 {
			vendor = signatures[0].vendor
			detail += ", " + signatures[0].detail
		} else if captcha != "" {
			vendor = captcha
		}
		return challengeResult{found: true, vendor: vendor, state: "waf_block", detail: detail}
	}
	if captcha != "" && interstitial(page) {
		vendor := captcha
		for _, candidate := range signatures {
			if candidate.vendor != "cloudflare" {
				vendor = candidate.vendor
				break
			}
		}
		if vendor == "turnstile" && strings.Contains(body, "/cdn-cgi/challenge-platform/") && challengeTitle.MatchString(title) {
			vendor = "cloudflare"
		}
		return challengeResult{found: true, vendor: vendor, state: "captcha", detail: captcha + " interstitial"}
	}
	if challengeTitle.MatchString(title) && page.words < 150 && (len(signatures) > 0 || captcha != "") {
		vendor := captcha
		if len(signatures) > 0 {
			vendor = signatures[0].vendor
		}
		return challengeResult{found: true, vendor: vendor, state: "captcha", detail: "title " + page.title}
	}
	if verdict := fetch.Classify(doc); verdict.Kind == fetch.Blocked && !strings.HasPrefix(verdict.Reason, "HTTP ") && page.words < 300 {
		return challengeResult{found: true, vendor: verdict.Vendor, state: "waf_block", detail: verdict.Reason}
	}
	return challengeResult{}
}

func matchWAFBlock(status int, text string) (string, string, bool) {
	for _, block := range wafBlocks {
		statusMatches := false
		for _, code := range block.status {
			if status == code {
				statusMatches = true
			}
		}
		if !statusMatches {
			continue
		}
		if match := block.pattern.FindString(text); match != "" {
			return block.vendor, "HTTP " + strconv.Itoa(status) + " " + match, true
		}
	}
	return "", "", false
}

func interstitial(page parsed) bool {
	if page.words >= 150 {
		return false
	}
	return page.doc.Find("a[href]").Length() < 5
}

var parkingHosts = []struct {
	vendor string
	host   string
	path   string
}{
	{"sedo", "sedoparking.com", ""},
	{"parkingcrew", "parkingcrew.net", ""},
	{"bodis", "bodis.com", ""},
	{"above", "above.com", ""},
	{"dan", "dan.com", ""},
	{"afternic", "afternic.com", ""},
	{"hugedomains", "hugedomains.com", ""},
	{"godaddy", "forsale.godaddy.com", ""},
	{"godaddy", "godaddy.com", "/domainsearch"},
	{"undeveloped", "undeveloped.com", ""},
}

var parkingNameServers = []struct {
	vendor string
	marker string
}{
	{"sedo", "sedoparking"},
	{"bodis", "bodis"},
	{"parkingcrew", "parkingcrew"},
	{"above", "above.com"},
}

var (
	parkingText       = regexp.MustCompile(`\b(?:this domain is for sale|buy this domain|domain may be for sale|related searches|sponsored listings)\b`)
	strongParkingText = []string{"this domain is for sale", "buy this domain", "domain may be for sale"}
)

func parkingHost(raw string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	path := strings.ToLower(parsed.Path)
	for _, candidate := range parkingHosts {
		if host == candidate.host || strings.HasSuffix(host, "."+candidate.host) {
			if candidate.path == "" || strings.HasPrefix(path, candidate.path) {
				return candidate.vendor, true
			}
		}
	}
	return "", false
}

func parkedNameServer(servers []string) (string, string, bool) {
	for _, server := range servers {
		lower := strings.TrimSuffix(strings.ToLower(server), ".")
		for _, candidate := range parkingNameServers {
			if strings.Contains(lower, candidate.marker) {
				return candidate.vendor, server, true
			}
		}
	}
	return "", "", false
}

func parkedVendorInHTML(body string) string {
	for _, candidate := range parkingHosts {
		if strings.Contains(body, candidate.host+candidate.path) {
			return candidate.vendor
		}
	}
	return ""
}

type placeholderRule struct {
	state   string
	pattern *regexp.Regexp
	title   bool
	words   int
}

var placeholderRules = []placeholderRule{
	{state: "default_page", pattern: regexp.MustCompile(`\bwelcome to nginx\b`), words: 300},
	{state: "default_page", pattern: regexp.MustCompile(`\bapache2 (?:ubuntu |debian |centos )?default page\b|\bapache http server test page\b|\btest page for the apache http server\b`), words: 600},
	{state: "default_page", pattern: regexp.MustCompile(`^iis windows server$|^iis\d* windows|internet information services`), title: true},
	{state: "default_page", pattern: regexp.MustCompile(`^it works!?$`), title: true},
	{state: "default_page", pattern: regexp.MustCompile(`^it works!`), words: 30},
	{state: "default_page", pattern: regexp.MustCompile(`\bfuture home of something quite cool\b|^default web site page$|\bcpanel\b.{0,80}\bdefault (?:web )?page\b|\bthere is no website configured at this address\b`), words: 400},
	{state: "default_page", pattern: regexp.MustCompile(`\bweb server's default page\b|\bplesk\b.{0,80}\bdefault page\b|\bdomain default page\b`), words: 400},
	{state: "default_page", pattern: regexp.MustCompile(`congratulations.{0,120}\blitespeed\b|\blitespeed web server\b.{0,80}(?:default page|successfully installed|is working)`), words: 400},
	{state: "coming_soon", pattern: regexp.MustCompile(`\b(?:coming soon|under construction|launching soon|maintenance mode)\b`), title: true},
	{state: "coming_soon", pattern: regexp.MustCompile(`\b(?:coming soon|under construction|launching soon|maintenance mode)\b`), words: 150},
}

var directoryTitle = regexp.MustCompile(`^index of /`)

func placeholderState(page parsed) (string, string) {
	title := strings.ToLower(page.title)
	text := strings.ToLower(page.text)
	if directoryTitle.MatchString(title) && (strings.Contains(text, "parent directory") || page.doc.Find("pre a[href],table a[href]").Length() > 0) {
		return "directory_listing", "title " + page.title
	}
	for _, rule := range placeholderRules {
		if rule.pattern.MatchString(title) {
			return rule.state, "title " + page.title
		}
		if rule.title {
			continue
		}
		if page.words <= rule.words {
			if match := rule.pattern.FindString(text); match != "" {
				return rule.state, "text " + match
			}
		}
	}
	return "", ""
}
