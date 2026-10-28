package tech

import "testing"

func TestSignaturesUseBoundaries(t *testing.T) {
	cases := []struct {
		category string
		corpus   string
		want     bool
	}{
		{CategoryBooking, `<a href="https://resy.com/cities/ny">`, true},
		{CategoryBooking, `<a href="https://theresy.com/x">`, false},
		{CategoryBooking, `<script src="https://assetmore.com/x.js">`, false},
		{CategoryConsent, `<div class="usercentrics-root">`, true},
		{CategoryConsent, `<div class="mydidomi">`, false},
		{CategoryEcommerce, `<script src="https://app.ecwid.com/script.js">`, true},
		{CategoryBNPL, `<script src="https://cdn.splitit.com/x.js">`, true},
		{CategoryEcommerce, `<meta content="nonprestashop">`, false},
	}
	for _, tc := range cases {
		var list []signature
		for _, sig := range widgetSignatures {
			if sig.category == tc.category {
				list = append(list, sig)
			}
		}
		if got := len(matchSignatures(tc.corpus, list)) > 0; got != tc.want {
			t.Errorf("%s matched = %v, want %v", tc.corpus, got, tc.want)
		}
	}
	if !containsBounded("https://www.bbb.org/us", "bbb.org") || containsBounded("https://abbb.org/", "bbb.org") {
		t.Error("containsBounded host boundary")
	}
}

func TestDetect(t *testing.T) {
	findings := Detect(Input{
		URL:     "https://example.com/",
		HTML:    `<html><head><script src="https://widget.intercom.io/widget/abc"></script><script src="https://www.google.com/recaptcha/api.js?render=explicit"></script></head><body><div class="g-recaptcha"></div></body></html>`,
		Headers: map[string]string{"server": "cloudflare", "cf-ray": "abc-LHR", "set-cookie": "_abck=1; Path=/, bm_sz=2; Path=/"},
	})
	want := map[[2]string]bool{{"Cloudflare", CategoryCDN}: false, {"intercom", CategoryChat}: false, {"akamai", CategoryAntibot}: false, {"recaptcha_v2", CategoryCaptcha}: false}
	for _, finding := range findings {
		key := [2]string{finding.Name, finding.Category}
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Errorf("missing %v in %+v", key, findings)
		}
	}
	cloudflare := 0
	for _, finding := range findings {
		if finding.Name == Cloudflare && finding.Category == CategoryCDN {
			cloudflare++
		}
	}
	if cloudflare != 1 {
		t.Errorf("Cloudflare listed %d times, want 1", cloudflare)
	}
}

func TestCaptchaVersions(t *testing.T) {
	if got := Captcha(`<script src="https://www.google.com/recaptcha/api.js?render=6Lc_key"></script>`); got != "recaptcha_v3" {
		t.Errorf("render key captcha = %q, want recaptcha_v3", got)
	}
	if got := Captcha(`<div class="cf-turnstile"></div>`); got != "turnstile" {
		t.Errorf("turnstile captcha = %q", got)
	}
	if got := Captcha(`<p>no captcha</p>`); got != "" {
		t.Errorf("plain page captcha = %q", got)
	}
}
