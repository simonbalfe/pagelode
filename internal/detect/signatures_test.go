package detect

import "testing"

func TestSignaturesUseBoundaries(t *testing.T) {
	cases := []struct {
		list   []signature
		corpus string
		want   bool
	}{
		{bookingSignatures, `<a href="https://resy.com/cities/ny">`, true},
		{bookingSignatures, `<a href="https://theresy.com/x">`, false},
		{bookingSignatures, `<script src="https://assetmore.com/x.js">`, false},
		{shopifySignatures, `<script src="https://cdn.shopify.com/s/files/theme.js">`, true},
		{shopifySignatures, `<script src="https://notcdn.shopify.com/x.js">`, false},
	}
	for _, tc := range cases {
		if got := len(matchSignatures(tc.corpus, tc.list)) > 0; got != tc.want {
			t.Errorf("%s matched = %v, want %v", tc.corpus, got, tc.want)
		}
	}
	if !programRule.urls.MatchString("https://app.impact.com/join") || programRule.urls.MatchString("https://socialimpact.com/") {
		t.Error("impact.com host anchoring")
	}
	if !containsBounded("https://www.bbb.org/us", "bbb.org") || containsBounded("https://abbb.org/", "bbb.org") {
		t.Error("containsBounded host boundary")
	}
}
