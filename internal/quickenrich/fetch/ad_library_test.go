package fetch

import (
	"errors"
	"testing"
	"time"
)

func TestParseAdLibrary(t *testing.T) {
	body := `for (;;);{"data":{"ad_library_main":{"search_results_connection":{"edges":[{"node":{"collated_results":[
{"ad_archive_id":"111","page_name":"HubSpot","start_date":1791442800,"snapshot":{"link_url":"https://www.hubspot.com/products/crm?utm_source=facebook","caption":"www.hubspot.com","cards":[]}},
{"ad_archive_id":"222","page_name":"Upwork","start_date":1791442800,"snapshot":{"link_url":"https://www.upwork.com/hire/hubspot-developers/","caption":"upwork.com","cards":[{"link_url":"https://l.facebook.com/l.php?u=https%3A%2F%2Fwww.upwork.com%2Fhire","caption":""}]}},
{"ad_archive_id":"111","page_name":"HubSpot","start_date":1791442800,"snapshot":{"link_url":"","caption":"","cards":[]}}
]}}]}}}}`
	ads, err := parseAdLibrary([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(ads) != 2 {
		t.Fatalf("ads = %d, want 2 after removing the repeated id", len(ads))
	}
	if got, want := ads[0].StartDate, time.Unix(1791442800, 0).UTC(); !got.Equal(want) {
		t.Fatalf("start date = %v, want %v", got, want)
	}
	if got := ads[0].LinkTo("hubspot.com"); got != "https://www.hubspot.com/products/crm?utm_source=facebook" {
		t.Fatalf("hubspot link = %q", got)
	}
	if got := ads[1].LinkTo("hubspot.com"); got != "" {
		t.Fatalf("upwork ad linked to hubspot.com through %q", got)
	}
	if got := ads[1].LinkTo("upwork.com"); got == "" {
		t.Fatal("upwork ad did not link to upwork.com")
	}
}

func TestLinkToIgnoresLookalikeHosts(t *testing.T) {
	ad := LibraryAd{Links: []string{"https://myhubspot.com/offer", "notexample.com"}}
	for _, domain := range []string{"hubspot.com", "example.com"} {
		if got := ad.LinkTo(domain); got != "" {
			t.Fatalf("%s matched %q", domain, got)
		}
	}
	shop := LibraryAd{Links: []string{"SHOP.EXAMPLE.COM"}}
	if shop.LinkTo("example.com") == "" {
		t.Fatal("subdomain caption did not match")
	}
}

func TestParseAdLibraryRateLimit(t *testing.T) {
	_, err := parseAdLibrary([]byte(`{"errors":[{"code":1675004,"message":"Rate limit exceeded"}]}`))
	if !errors.Is(err, errAdLibraryRateLimited) {
		t.Fatalf("err = %v, want rate limited", err)
	}
}
