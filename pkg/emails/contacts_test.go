package emails

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

func TestContactExtraction(t *testing.T) {
	contacts := newContactSet()
	home := `<html><head><script type="application/ld+json">{"@context":"https://schema.org","@type":"Organization","telephone":"+1 (617) 555-0100","address":{"@type":"PostalAddress","streetAddress":"2 Canal Park","addressLocality":"Cambridge","addressRegion":"MA","postalCode":"02141","addressCountry":"US"},"employee":{"@type":"Person","telephone":"+1 999 555 0000","address":{"@type":"PostalAddress","streetAddress":"9 Private Road","addressLocality":"Boston","addressRegion":"MA","postalCode":"02110"}}}</script>
<script src="https://cdn.yextapis.com/locator.js"></script></head>
<body><p>Serving clients from over 50 offices worldwide.</p>
<footer>Visit 2 Canal Park, Cambridge, MA 02141 today.</footer></body></html>`
	contact := `<html><body>
<p>Call (212) 555-4464 ORDER Joe's 216 Bedford Avenue Brooklyn, NY 11249</p>
<div><h3>Headquarters</h3><address>100 Main Street, Suite 200<br>Springfield, IL 62701</address></div>
<div><h3>Mailing address</h3><address>PO Box 55, Springfield, IL 62702</address></div>
<p>Registered agent: 500 Agent Road, Dover, DE 19901</p>
<iframe src="https://www.google.com/maps/embed/v1/place?q=77+Harbor+Drive,+Seattle,+WA+98101"></iframe>
<section><p>Our London office</p><div itemscope itemtype="https://schema.org/PostalAddress"><span itemprop="streetAddress">10 Downing Street</span><span itemprop="addressLocality">London</span><span itemprop="postalCode">SW1A 2AA</span><span itemprop="addressCountry">UK</span></div></section>
<a href="tel:+1-617-555-0100">Main</a><a href="tel:%2B1%20212%20555%204464">Store</a><a href="tel:12">Bad</a>
</body></html>`
	links := []target{{url: "https://example.com/locations/boston"}, {url: "https://example.com/locations/miami"}, {url: "https://example.com/locations/search"}, {url: "https://example.com/blog/post"}}
	contacts.scan(home, "https://example.com/", pageHome, links)
	contacts.scan(contact, "https://example.com/contact?token=secret", pageContact, nil)
	contacts.scan(`<p>1 Ignored Street, Austin, TX 78701</p>`, "https://example.com/blog/post", pageOther, nil)
	result := contacts.result()

	raw := map[string]PostalAddress{}
	for _, address := range result.Addresses {
		raw[address.Raw] = address
	}
	if len(result.Addresses) != 5 {
		t.Fatalf("addresses: %#v", result.Addresses)
	}
	hq := result.Addresses[0]
	if !hq.Headquarters || hq.Street != "2 Canal Park" || hq.City != "Cambridge" || hq.Region != "MA" || hq.PostalCode != "02141" || hq.Country != "US" || hq.Method != "json_ld" || hq.SourceURL != "https://example.com/" {
		t.Fatalf("headquarters: %#v", hq)
	}
	main, ok := raw["100 Main Street, Suite 200 Springfield, IL 62701"]
	if !ok || main.Street != "100 Main Street Suite 200" || main.City != "Springfield" || main.Method != "address_element" || main.Headquarters || strings.Contains(main.SourceURL, "secret") {
		t.Fatalf("address element: %#v", raw)
	}
	if bedford, ok := raw["216 Bedford Avenue Brooklyn, NY 11249"]; !ok || bedford.Street != "216 Bedford Avenue" || bedford.Method != "text" {
		t.Fatalf("text address: %#v", raw)
	}
	if seattle, ok := raw["77 Harbor Drive, Seattle, WA 98101"]; !ok || seattle.Method != "map_embed" {
		t.Fatalf("map address: %#v", raw)
	}
	if london, ok := raw["10 Downing Street, London, SW1A 2AA, UK"]; !ok || london.Method != "microdata" || london.PostalCode != "SW1A 2AA" {
		t.Fatalf("microdata address: %#v", raw)
	}
	for text := range raw {
		if strings.Contains(text, "Box") || strings.Contains(text, "Agent") || strings.Contains(text, "Private") || strings.Contains(text, "Ignored") {
			t.Fatalf("excluded address kept: %q", text)
		}
	}
	if len(result.Phones) != 2 || result.Phones[0].Number != "+1 (617) 555-0100" || result.Phones[0].Method != "json_ld" || result.Phones[1].Number != "+1 212 555 4464" || result.Phones[1].Method != "tel_link" {
		t.Fatalf("phones: %#v", result.Phones)
	}
	if result.StoreLocator == nil || result.StoreLocator.Vendor != "Yext" || result.StoreLocator.Path != "/locations/" || result.StoreLocator.LocationURLs != 2 {
		t.Fatalf("store locator: %#v", result.StoreLocator)
	}
	if result.LocationCount != 5 || result.ClaimedLocations != "over 50 offices" {
		t.Fatalf("counts: %d %q", result.LocationCount, result.ClaimedLocations)
	}
}

func TestAddressKeyNormalizesVariants(t *testing.T) {
	if addressKey("100 Main Street, Suite 4", "62701-1234", "") != addressKey("100 main st", "62701", "") {
		t.Fatal("street variants should share a key")
	}
	contacts := newContactSet()
	contacts.scan(`<body><p>100 Main Street, Springfield, IL 62701</p><p>100 Main St. Springfield, IL 62701</p></body>`, "https://example.com/", pageHome, nil)
	if result := contacts.result(); len(result.Addresses) != 1 || result.LocationCount != 1 || result.StoreLocator != nil {
		t.Fatalf("dedupe: %#v", result)
	}
}

func TestContactPageKind(t *testing.T) {
	for _, test := range []struct {
		url   string
		depth int
		want  int
	}{
		{"https://example.com/", 1, pageHome},
		{"https://example.com/en/contact-us", 1, pageContact},
		{"https://example.com/locations/boston", 2, pageLocations},
		{"https://example.com/about", 1, pageAbout},
		{"https://example.com/blog/constant-contact-webinar", 1, pageOther},
		{"https://example.com/blog/post", 0, pageHome},
	} {
		if got := contactPageKind(test.url, test.depth); got != test.want {
			t.Errorf("%s: got %d, want %d", test.url, got, test.want)
		}
	}
}

func TestFindReturnsContactsOnlyWhenRequested(t *testing.T) {
	loader := loadFunc(func(_ context.Context, target string, _ Options) (fetch.Document, error) {
		html := `<a href="/contact">Contact</a><p>hello@example.org</p>`
		if strings.HasSuffix(target, "/contact") {
			html = `<address>9 Elm Street, Austin, TX 78701</address><a href="tel:+15125550100">Call</a>`
		}
		return fetch.Document{FinalURL: target, HTML: html, StatusCode: 200}, nil
	})
	service := New(loader, fetch.NewLimiter(1, 10), 1)
	report, err := service.Find(context.Background(), Request{URL: "https://example.com", MaxPages: 2, Render: "never"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Contacts != nil {
		t.Fatalf("contacts without request: %#v", report.Contacts)
	}
	encoded, _ := json.Marshal(report)
	if strings.Contains(string(encoded), "phones") {
		t.Fatalf("unexpected contact fields: %s", encoded)
	}
	report, err = service.Find(context.Background(), Request{URL: "https://example.com", MaxPages: 2, Render: "never", Addresses: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Contacts == nil || len(report.Addresses) != 1 || report.Addresses[0].SourceURL != "https://example.com/contact" || len(report.Phones) != 1 || report.Phones[0].Number != "+15125550100" {
		t.Fatalf("contacts: %#v", report.Contacts)
	}
	encoded, _ = json.Marshal(report)
	if !strings.Contains(string(encoded), `"addresses":[{"street":"9 Elm Street"`) || !strings.Contains(string(encoded), `"phones":[{"number":"+15125550100"`) {
		t.Fatalf("encoded: %s", encoded)
	}
}
