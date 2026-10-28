package sitemap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func pageURLs(pages []Page, pageType string) []string {
	var result []string
	for _, page := range pages {
		if page.Type == pageType {
			result = append(result, page.URL)
		}
	}
	return result
}

func prepared(document, pageURL string) []link {
	all := dedupLinks(extractLinks(document, pageURL, registeredDomain(hostOf(pageURL))), nil)
	matchLinks(all)
	return all
}

func TestTokens(t *testing.T) {
	cases := []struct {
		url, keyword string
		want         bool
	}{
		{"https://a.com/about-us", "about us", true},
		{"https://a.com/steam", "team", false},
		{"https://a.com/our_team/x", "team", true},
		{"https://a.com/x/y/team", "team", false},
		{"https://a.com/whoweare", "whoweare", true},
		{"https://a.com/blog/our-team-grows", "team", false},
		{"https://a.com/changelog/2026-09-14-loops-for-product-management", "management", false},
		{"https://a.com/changelog/2026-09-14-loops-for-product-management", "product", false},
		{"https://a.com/webinars/home-office-tips", "office", false},
		{"https://a.com/plans-and-pricing", "plans and pricing", true},
		{"https://a.com/plans-and-pricing", "pricing", true},
		{"https://a.com/en/case-studies", "case studies", true},
		{"https://a.com/our-team", "team", true},
		{"https://a.com/meet-the-team", "team", true},
		{"https://a.com/contact-sales", "contact", true},
		{"https://a.com/pricing-plans", "pricing", true},
		{"https://a.com/company-overview", "company", true},
		{"https://a.com/resources/case-studies", "case studies", true},
		{"https://a.com/teams", "team", false},
	}
	for _, c := range cases {
		if got := tokensMatch(pathTokens(c.url), c.keyword); got != c.want {
			t.Errorf("%s %s: got %v", c.url, c.keyword, got)
		}
	}
}

func TestExtractMatchSelect(t *testing.T) {
	page := `<html><body><header><nav><ul>
<li><a href="/products">Products</a></li>
<li><a href="/plans/team">Team plan</a></li>
<li><a href="/products/crm">CRM</a></li>
</ul></nav></header>
<main><a href="/company">company</a><a href="/our-team">Our team</a><a href="/contact-sales">Contact sales</a><a href="/careers" aria-label="Careers"></a><a href="/help"><img alt="Help center"></a></main>
<footer><a href="/contact/">Contact</a><a href="mailto:Hi@A.com">Mail</a><a href="https://x.org/?utm_source=1">X</a><a href="#">t</a></footer>
</body></html>`
	all := prepared(page, "https://www.a.com/")
	byURL := map[string]link{}
	for _, l := range all {
		byURL[l.url] = l
	}
	if hasType(byURL["https://www.a.com/plans/team"], PageTeam) {
		t.Error("product-menu team matched")
	}
	if hasType(byURL["https://www.a.com/company"], PageAbout) {
		t.Error("body company matched about")
	}
	if _, ok := byURL["mailto:hi@a.com"]; ok {
		t.Error("mailto kept")
	}
	if l, ok := byURL["https://x.org"]; !ok || l.internal {
		t.Error("utm not stripped or external marked internal")
	}
	if l := byURL["https://www.a.com/careers"]; l.anchor != "Careers" || l.region != regionBody {
		t.Errorf("aria-label anchor %+v", l)
	}
	if l := byURL["https://www.a.com/contact"]; l.region != regionFooter {
		t.Errorf("footer region %+v", l)
	}
	pages := selectPages(all, "https://www.a.com/")
	if got := pageURLs(pages, PageContact); len(got) != 1 || got[0] != "https://www.a.com/contact" {
		t.Errorf("contact %v", got)
	}
	if got := pageURLs(pages, PageTeam); len(got) != 1 || got[0] != "https://www.a.com/our-team" {
		t.Errorf("team %v", got)
	}
	if got := pageURLs(pages, PageProducts); len(got) != 2 {
		t.Errorf("products %v", got)
	}
	if got := pageURLs(pages, PageCareers); len(got) != 1 || got[0] != "https://www.a.com/careers" {
		t.Errorf("careers %v", got)
	}
	if got := pageURLs(pages, PageDocs); len(got) != 1 || got[0] != "https://www.a.com/help" {
		t.Errorf("docs %v", got)
	}
}

func TestTieBreak(t *testing.T) {
	all := []link{
		{url: "https://a.com/pricing-plans", internal: true, region: regionBody},
		{url: "https://a.com/pricing", internal: true, region: regionBody},
	}
	matchLinks(all)
	if got := pageURLs(selectPages(all, "https://a.com"), PagePricing); len(got) != 1 || got[0] != "https://a.com/pricing" {
		t.Errorf("tie %v", got)
	}
}

func TestProductMenu(t *testing.T) {
	page := `<html><body><header><nav><ul>
<li><a href="/products">Products</a><ul>
<li><a href="/crm">CRM</a></li>
<li><a href="/analytics">Analytics</a></li>
<li><a href="/integrations">Integrations</a></li>
<li><a href="/login">Log in</a></li>
<li><a href="https://other.com/tool">Tool</a></li>
</ul></li>
<li><a href="/pricing">Pricing</a></li>
<li><a href="/blog">Blog</a></li>
</ul></nav></header></body></html>`
	got := pageURLs(selectPages(prepared(page, "https://a.com/"), "https://a.com/"), PageProducts)
	want := []string{"https://a.com/products", "https://a.com/crm", "https://a.com/analytics"}
	if len(got) != len(want) {
		t.Fatalf("products %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("products %v", got)
		}
	}
}

func TestTrustPriority(t *testing.T) {
	all := []link{
		{url: "https://a.com/privacy", anchor: "Privacy", internal: true, region: regionFooter},
		{url: "https://a.com/legal", anchor: "Legal", internal: true, region: regionFooter},
		{url: "https://a.com/security", anchor: "Security", internal: true, region: regionFooter},
	}
	matchLinks(all)
	if got := pageURLs(selectPages(all, "https://a.com"), PageTrust); len(got) != 1 || got[0] != "https://a.com/security" {
		t.Errorf("trust %v", got)
	}
}

func TestExternalSitemap(t *testing.T) {
	all := []link{
		{url: "https://other.com/pricing", internal: false, region: regionSitemap},
	}
	matchLinks(all)
	if len(all[0].types) != 0 {
		t.Errorf("external sitemap matched %v", all[0].types)
	}
}

func TestClassifyPagesFallsBackToSitemap(t *testing.T) {
	pages := ClassifyPages(`<header><a href="/pricing">Pricing</a></header>`, "https://a.com/", []string{"https://a.com/pricing/", "https://a.com/about-us", "https://other.com/contact"})
	if got := pageURLs(pages, PagePricing); len(got) != 1 || got[0] != "https://a.com/pricing" {
		t.Errorf("pricing %v", got)
	}
	about := pageURLs(pages, PageAbout)
	if len(about) != 1 || about[0] != "https://a.com/about-us" {
		t.Fatalf("about %v", about)
	}
	for _, page := range pages {
		if page.Type == PageAbout && (page.Source != sourceSitemap || page.Region != "" || page.Anchor != "") {
			t.Errorf("sitemap page %+v", page)
		}
		if page.Type == PagePricing && (page.Source != sourceLink || page.Region != regionHeader || page.Anchor != "Pricing") {
			t.Errorf("link page %+v", page)
		}
	}
	if got := pageURLs(pages, PageContact); len(got) != 0 {
		t.Errorf("external contact %v", got)
	}
}

func TestMapTypesSkipsDeadPages(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sitemap.xml":
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprintf(w, `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>%s/about-us</loc></url></urlset>`, server.URL)
		case "/":
			fmt.Fprint(w, `<html><body><nav><a href="/about">About</a><a href="/contact">Contact</a><a href="/pricing">Pricing</a></nav></body></html>`)
		case "/about", "/about-us", "/pricing":
			fmt.Fprint(w, `<html><head><title>Page</title></head><body><p>Content</p></body></html>`)
		case "/contact":
			fmt.Fprint(w, `<html><head><title>Page not found</title></head><body><p>Missing</p></body></html>`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()

	report, err := newService().Map(context.Background(), Request{URL: server.URL, Types: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := pageURLs(report.Pages, PageAbout); len(got) != 1 || got[0] != server.URL+"/about" {
		t.Errorf("about %v", got)
	}
	if got := pageURLs(report.Pages, PageContact); len(got) != 0 {
		t.Errorf("soft 404 contact selected %v", got)
	}
	if got := pageURLs(report.Pages, PagePricing); len(got) != 1 {
		t.Errorf("pricing %v", got)
	}

	limited, err := newService().Map(context.Background(), Request{URL: server.URL, Types: true, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := pageURLs(limited.Pages, PagePricing); len(got) != 1 {
		t.Errorf("start page not read when crawl was skipped: %v", limited.Pages)
	}
}
