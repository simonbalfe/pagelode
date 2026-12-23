package tech

import (
	"regexp"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/textmatch"
)

const Cloudflare = "Cloudflare"

type headerSignal struct {
	vendor string
	name   string
	prefix bool
	value  string
}

type cookieSignal struct {
	vendor string
	name   string
	prefix bool
}

type markerSignal struct {
	vendor  string
	markers []string
}

var antibotHeaders = []headerSignal{
	{vendor: "cloudflare", name: "cf-mitigated", value: "challenge"},
	{vendor: "datadome", name: "x-datadome"},
	{vendor: "imperva", name: "x-iinfo"},
	{vendor: "kasada", name: "x-kpsdk-", prefix: true},
	{vendor: "aws_waf", name: "x-amzn-waf-", prefix: true},
	{vendor: "sucuri", name: "x-sucuri-id"},
	{vendor: "sucuri", name: "server", value: "sucuri/cloudproxy"},
}

var antibotCookies = []cookieSignal{
	{vendor: "akamai", name: "_abck"},
	{vendor: "akamai", name: "bm_sz"},
	{vendor: "perimeterx", name: "_px", prefix: true},
	{vendor: "datadome", name: "datadome"},
	{vendor: "imperva", name: "incap_ses_", prefix: true},
	{vendor: "imperva", name: "visid_incap_", prefix: true},
	{vendor: "aws_waf", name: "aws-waf-token"},
}

var antibotMarkers = []markerSignal{
	{vendor: "cloudflare", markers: []string{"/cdn-cgi/challenge-platform/"}},
	{vendor: "perimeterx", markers: []string{"px-captcha", "client.perimeterx.net"}},
	{vendor: "datadome", markers: []string{"captcha-delivery.com"}},
	{vendor: "aws_waf", markers: []string{"aws-waf-token"}},
}

var antibotTechnologies = map[string]string{
	"Cloudflare Bot Management":        "cloudflare",
	"DataDome":                         "datadome",
	"PerimeterX":                       "perimeterx",
	"Imperva":                          "imperva",
	"Incapsula":                        "imperva",
	"Akamai Bot Manager":               "akamai",
	"Akamai Web Application Protector": "akamai",
	"Kasada":                           "kasada",
	"AWS WAF Captcha":                  "aws_waf",
	"Sucuri":                           "sucuri",
}

var captchaMarkers = []markerSignal{
	{vendor: "turnstile", markers: []string{"challenges.cloudflare.com/turnstile", "cf-turnstile"}},
	{vendor: "hcaptcha", markers: []string{"hcaptcha.com/1/api.js", "js.hcaptcha.com", "h-captcha", "hcaptcha.com"}},
	{vendor: "recaptcha_enterprise", markers: []string{"recaptcha/enterprise.js", "grecaptcha.enterprise"}},
	{vendor: "recaptcha_v3", markers: []string{"grecaptcha.execute"}},
	{vendor: "recaptcha_v2", markers: []string{"g-recaptcha", "recaptcha/api.js", "recaptcha/api2", "www.google.com/recaptcha", "www.recaptcha.net/recaptcha"}},
}

var recaptchaRender = regexp.MustCompile(`recaptcha/(?:api|enterprise)\.js\?[^"'\s]*render=([a-z0-9_-]+)`)

var cloudflareCookies = []string{"__cf_bm", "cf_clearance", "__cflb"}

func Protection(input Input) []Finding {
	return protection(input, lowerHTML(input.HTML))
}

func protection(input Input, body string) []Finding {
	var findings []Finding
	findings = append(findings, CloudflareSignals(input)...)
	if len(findings) == 0 {
		if index := strings.Index(body, "/cdn-cgi/"); index >= 0 {
			findings = append(findings, Finding{Name: Cloudflare, Category: CategoryCDN, Confidence: ConfidenceMedium, Evidence: "html " + snippet(body, index, index+9)})
		}
	}
	findings = append(findings, antibotSignals(input, body)...)
	findings = append(findings, captchas(body)...)
	return findings
}

func CloudflareSignals(input Input) []Finding {
	var findings []Finding
	add := func(evidence string) {
		findings = append(findings, Finding{Name: Cloudflare, Category: CategoryCDN, Confidence: ConfidenceHigh, Evidence: evidence})
	}
	if server, ok := header(input.Headers, "server"); ok && strings.Contains(strings.ToLower(server), "cloudflare") {
		add("header server: " + server)
	}
	for _, name := range []string{"cf-ray", "cf-cache-status"} {
		if value, ok := header(input.Headers, name); ok && value != "" {
			add("header " + name + ": " + value)
		}
	}
	for _, cookie := range CookieNames(input) {
		if slices.Contains(cloudflareCookies, strings.ToLower(cookie)) {
			add("cookie " + cookie)
		}
	}
	return findings
}

func antibotSignals(input Input, body string) []Finding {
	var findings []Finding
	add := func(vendor, evidence string) {
		findings = append(findings, Finding{Name: vendor, Category: CategoryAntibot, Confidence: ConfidenceHigh, Evidence: evidence})
	}
	for name, value := range input.Headers {
		name = strings.ToLower(name)
		lowerValue := strings.ToLower(value)
		for _, candidate := range antibotHeaders {
			if candidate.prefix && strings.HasPrefix(name, candidate.name) || !candidate.prefix && name == candidate.name {
				if candidate.value == "" || strings.Contains(lowerValue, candidate.value) {
					add(candidate.vendor, "header "+name+": "+value)
				}
			}
		}
	}
	for _, cookie := range CookieNames(input) {
		lower := strings.ToLower(cookie)
		for _, candidate := range antibotCookies {
			if candidate.prefix && strings.HasPrefix(lower, candidate.name) || !candidate.prefix && lower == candidate.name {
				add(candidate.vendor, "cookie "+cookie)
			}
		}
	}
	for _, candidate := range antibotMarkers {
		for _, marker := range candidate.markers {
			if containsBounded(body, marker) {
				add(candidate.vendor, "html "+marker)
				break
			}
		}
	}
	return findings
}

func Captcha(html string) string {
	found := captchas(lowerHTML(html))
	if len(found) == 0 {
		return ""
	}
	return found[0].Name
}

func captchas(body string) []Finding {
	var findings []Finding
	recaptcha := false
	for _, candidate := range captchaMarkers {
		recaptchaFamily := strings.HasPrefix(candidate.vendor, "recaptcha")
		if recaptchaFamily && recaptcha {
			continue
		}
		for _, marker := range candidate.markers {
			if !containsBounded(body, marker) {
				continue
			}
			vendor := candidate.vendor
			if vendor == "recaptcha_v2" {
				if match := recaptchaRender.FindStringSubmatch(body); match != nil && match[1] != "explicit" && match[1] != "onload" {
					vendor = "recaptcha_v3"
				}
			}
			recaptcha = recaptcha || recaptchaFamily
			findings = append(findings, Finding{Name: vendor, Category: CategoryCaptcha, Confidence: ConfidenceHigh, Evidence: "html " + marker})
			break
		}
	}
	return findings
}

func CookieNames(input Input) []string {
	var names []string
	for _, cookie := range input.Cookies {
		name, _, _ := strings.Cut(cookie, "=")
		name = strings.TrimSpace(name)
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	value, _ := header(input.Headers, "set-cookie")
	for _, line := range strings.Split(value, "\n") {
		for _, part := range strings.Split(line, ", ") {
			name, _, ok := strings.Cut(part, "=")
			name = strings.TrimSpace(name)
			if !ok || name == "" || strings.ContainsAny(name, " ;") || cookieAttribute(name) || slices.Contains(names, name) {
				continue
			}
			names = append(names, name)
		}
	}
	return names
}

func cookieAttribute(name string) bool {
	switch strings.ToLower(name) {
	case "expires", "max-age", "domain", "path", "samesite", "secure", "httponly", "priority", "partitioned":
		return true
	}
	return false
}

func containsBounded(text string, needle string) bool {
	for offset := 0; offset <= len(text); {
		index := strings.Index(text[offset:], needle)
		if index < 0 {
			return false
		}
		index += offset
		if index == 0 || needle == "" || !wordByte(needle[0]) || !wordByte(text[index-1]) {
			return true
		}
		offset = index + 1
	}
	return false
}

func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func lowerHTML(raw string) string {
	if len(raw) > maxCorpusBytes {
		raw = raw[:maxCorpusBytes]
	}
	return textmatch.ASCIILower(raw)
}
