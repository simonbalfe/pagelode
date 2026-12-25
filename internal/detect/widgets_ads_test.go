package detect

import (
	"slices"
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
)

func adTagNetworks(t *testing.T, html string) []string {
	t.Helper()
	page := testPage(t, "home", model.PageHome, "https://example.com/", "Example", html)
	findings := NewFindings()
	detectAdTags([]model.Page{page}, nil, findings)
	finding, ok := findings.Get("ad_pixels")
	if !ok {
		return nil
	}
	return finding.Value.([]string)
}

func TestAdTagsEachNetwork(t *testing.T) {
	html := `<script async src="https://www.googletagmanager.com/gtag/js?id=AW-123456789"></script>
<script>gtag('config', 'AW-123456789');</script>
<script>!function(f,b,e,v,n,t,s){}(window,document,'script','https://connect.facebook.net/en_US/fbevents.js');fbq('init', '1234567890');</script>
<script>_linkedin_partner_id = "12345";</script><script src="https://snap.licdn.com/li.lms-analytics/insight.min.js"></script>`
	if got := adTagNetworks(t, html); !slices.Equal(got, []string{"google_ads", "linkedin", "meta"}) {
		t.Fatalf("networks = %v", got)
	}
}

func TestAdTagsIgnoreAnalyticsAndSocialSDKs(t *testing.T) {
	html := `<script async src="https://www.googletagmanager.com/gtag/js?id=G-ABC123XYZ"></script>
<script>gtag('config', 'G-ABC123XYZ');</script>
<script src="https://connect.facebook.net/en_US/sdk.js#xfbml=1"></script>
<a href="https://www.linkedin.com/company/example">LinkedIn</a>`
	if got := adTagNetworks(t, html); len(got) != 0 {
		t.Fatalf("analytics and social SDKs counted as ad tags: %v", got)
	}
}

func TestAdLibraries(t *testing.T) {
	started := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	live := model.AdLibrary{Library: "meta", Query: "example.com", Results: 3, Ads: []model.LibraryAd{{ID: "123", PageName: "Example", StartDate: started, LinkURL: "https://www.example.com/demo", URL: "https://www.facebook.com/ads/library/?id=123"}}}
	cases := []struct {
		name      string
		libraries []model.AdLibrary
		want      []string
		reason    string
	}{
		{"live ad", []model.AdLibrary{live}, []string{"meta"}, ""},
		{"checked with no matching ads", []model.AdLibrary{{Library: "meta", Query: "example.com", Results: 12}}, nil, ""},
		{"lookup failed", []model.AdLibrary{{Library: "meta", Query: "example.com", Error: "rate limited"}}, nil, "ad_library_failed"},
		{"not checked", nil, nil, "ad_library_not_checked"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			findings := NewFindings()
			detectAdLibraries(model.Site{AdLibraries: test.libraries}, findings)
			finding, ok := findings.Get(attrAdLibraryAds)
			if test.want != nil {
				if !ok || !slices.Equal(finding.Value.([]string), test.want) {
					t.Fatalf("value = %v, want %v", finding.Value, test.want)
				}
				if proof := finding.Evidence[0]; proof.Rule != "ad_library_ads.meta_active" || proof.Matched != "https://www.example.com/demo" {
					t.Fatalf("proof = %+v", proof)
				}
				return
			}
			if ok {
				t.Fatalf("value = %v, want unset", finding.Value)
			}
			if reason := findings.unknown[attrAdLibraryAds]; reason != test.reason {
				t.Fatalf("null reason = %q, want %q", reason, test.reason)
			}
		})
	}
}
