package crawl

import "testing"

func TestLinkInBioHost(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://linktr.ee/acmewidgets", true},
		{"https://www.linktr.ee/acmewidgets", true},
		{"https://beacons.ai/acmewidgets", true},
		{"https://acmewidgets.bio.link/", true},
		{"https://hoo.be/acmewidgets", true},
		{"https://acmewidgets.com/", false},
		{"https://linktree-acme.com/", false},
		{"https://shop.acmewidgets.com/linktr.ee", false},
	}
	for _, current := range cases {
		if got := linkInBioHost(current.url); got != current.want {
			t.Errorf("linkInBioHost(%q) = %v, want %v", current.url, got, current.want)
		}
	}
}

func TestParkingHost(t *testing.T) {
	cases := []struct {
		url    string
		vendor string
		parked bool
	}{
		{"https://www.expireddomains.com/domain/acmewidgets.com", "expireddomains", true},
		{"https://sedo.com/search/details/?domain=acmewidgets.com", "sedo", true},
		{"https://www.hugedomains.com/domain_profile.cfm?d=acmewidgets.com", "hugedomains", true},
		{"https://www.godaddy.com/domainsearch/find?domainToCheck=acmewidgets.com", "godaddy", true},
		{"https://forsale.godaddy.com/acmewidgets.com", "godaddy", true},
		{"https://www.buydomains.com/lander/acmewidgets.com", "buydomains", true},
		{"https://www.squadhelp.com/name/acmewidgets.com", "squadhelp", true},
		{"https://www.godaddy.com/websites", "", false},
		{"https://acmewidgets.com/", "", false},
		{"https://notsedo.com/", "", false},
	}
	for _, current := range cases {
		vendor, parked := parkingHost(current.url)
		if vendor != current.vendor || parked != current.parked {
			t.Errorf("parkingHost(%q) = %q, %v, want %q, %v", current.url, vendor, parked, current.vendor, current.parked)
		}
	}
}
