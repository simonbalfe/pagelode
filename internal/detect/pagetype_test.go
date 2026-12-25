package detect

import (
	"strings"
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

const integrationLogosHTML = `<main><ul><li><img alt="Salesforce logo"></li><li><img alt="HubSpot"></li><li><img alt="Slack"></li><li><img alt="Zendesk"></li></ul></main>`

func testPage(t *testing.T, id string, pageType string, url string, title string, html string) model.Page {
	return model.Page{PageID: id, CrawlID: t.Name(), PageType: pageType, HTTPStatus: 200, RequestedURL: url, FinalURL: url, Title: title, WordCount: len(strings.Fields(html)), HTML: "<html><head><title>" + title + "</title></head><body>" + html + "</body></html>"}
}

func testLink(url string, region string, anchor string) model.Link {
	return model.Link{URLNormalized: url, HrefRaw: url, IsInternal: true, Region: region, AnchorText: anchor, SeenOnPages: 1}
}

func testSnapshot(t *testing.T, pages []model.Page, links []model.Link) model.Snapshot {
	home := testPage(t, "home", model.PageHome, "https://example.com/", "Example", "<p>home</p>")
	return model.Snapshot{Site: model.Site{CrawlID: t.Name(), FinalURL: "https://example.com/"}, Pages: append([]model.Page{home}, pages...), Links: links}
}

func longText(words int) string {
	return "<main><p>" + strings.Repeat("partner word ", words/2) + "</p></main>"
}

func TestKeywordPath(t *testing.T) {
	cases := []struct {
		path     string
		keywords []string
		want     bool
	}{
		{"/partners", []string{"partners"}, true},
		{"/company/partner-program", []string{"partner program"}, true},
		{"/become-a-partner", []string{"partner"}, true},
		{"/mrbeast-partners-with-mastercard", []string{"partners"}, false},
		{"/blog/mrbeast-partners-with-mastercard", []string{"partners"}, false},
		{"/continuous-integration-explained", []string{"integration"}, false},
		{"/allscripts-integration-for-healthcare", []string{"integration"}, false},
		{"/a/b/integrations", []string{"integrations"}, false},
		{"/our-work", []string{"our work"}, true},
		{"/success-stories", []string{"success stories"}, true},
	}
	for _, c := range cases {
		if got := keywordPath(c.path, c.keywords); got != c.want {
			t.Errorf("keywordPath(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func validPartnersPages(t *testing.T, page model.Page, links []model.Link) int {
	pages, _ := newInventory(testSnapshot(t, []model.Page{page}, links), NewFindings()).typedPages(model.PagePartners)
	return len(pages)
}

func TestPartnersArticleIgnored(t *testing.T) {
	url := "https://example.com/mrbeast-partners-with-mastercard"
	page := testPage(t, "partners", model.PagePartners, url, "MrBeast partners with Mastercard", longText(240))
	if validPartnersPages(t, page, []model.Link{testLink(url, model.RegionBody, "MrBeast partners with Mastercard")}) != 0 {
		t.Fatal("article slug counted as partners page")
	}
}

func TestPartnersBlogPostIgnored(t *testing.T) {
	url := "https://example.com/partners"
	page := testPage(t, "partners", model.PagePartners, url, "Partners", `<script type="application/ld+json">{"@graph":[{"@type":"BlogPosting","headline":"x"}]}</script>`+longText(240))
	if validPartnersPages(t, page, []model.Link{testLink(url, model.RegionFooter, "Partners")}) != 0 {
		t.Fatal("blog post counted as partners page")
	}
}

func TestPartnersGenuine(t *testing.T) {
	url := "https://example.com/partners"
	page := testPage(t, "partners", model.PagePartners, url, "Our partners", longText(240))
	if validPartnersPages(t, page, []model.Link{testLink(url, model.RegionFooter, "Partners")}) != 1 {
		t.Fatal("footer /partners not counted")
	}
}

func TestPartnersProbe(t *testing.T) {
	page := testPage(t, "partners", model.PagePartners, "https://example.com/partners", "Partner network", longText(240))
	if validPartnersPages(t, page, nil) != 1 {
		t.Fatal("probed /partners not counted")
	}
}

func TestIntegrationsArticleIgnored(t *testing.T) {
	for _, slug := range []string{"continuous-integration-explained", "allscripts-integration-for-healthcare"} {
		url := "https://example.com/" + slug
		page := testPage(t, slug, model.PageIntegrations, url, "Continuous Integration Explained", integrationLogosHTML)
		findings := NewFindings()
		newInventory(testSnapshot(t, []model.Page{page}, []model.Link{testLink(url, model.RegionBody, "integration")}), findings).integrationsPage()
		if _, ok := findings.Get("integration_names"); ok {
			t.Errorf("%s counted as integrations page", slug)
		}
	}
}

func TestIntegrationsMobileAppsPageIgnored(t *testing.T) {
	url := "https://example.com/apps"
	html := integrationLogosHTML + `<main><a href="https://apps.apple.com/us/app/news/id123456">App Store</a></main>`
	page := testPage(t, "apps", model.PageIntegrations, url, "Our apps", html)
	findings := NewFindings()
	newInventory(testSnapshot(t, []model.Page{page}, []model.Link{testLink(url, model.RegionNav, "Apps")}), findings).integrationsPage()
	if _, ok := findings.Get("integration_names"); ok {
		t.Fatal("news /apps page counted as integrations page")
	}
}

func TestIntegrationsGenuine(t *testing.T) {
	url := "https://example.com/integrations"
	page := testPage(t, "integrations", model.PageIntegrations, url, "Integrations", integrationLogosHTML)
	page.Markdown = "Integrations. Connect your tools and sync data with the apps you use."
	findings := NewFindings()
	newInventory(testSnapshot(t, []model.Page{page}, []model.Link{testLink(url, model.RegionHeader, "Integrations")}), findings).integrationsPage()
	if _, ok := findings.Get("integration_names"); !ok {
		t.Fatal("header /integrations not counted")
	}
}
