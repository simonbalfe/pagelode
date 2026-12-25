package links

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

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
<main><a href="/company">company</a><a href="/our-team">Our team</a><a href="/contact-sales">Contact sales</a></main>
<footer><a href="/contact/">Contact</a><a href="mailto:Hi@A.com">Mail</a><a href="https://x.org/?utm_source=1">X</a><a href="#">t</a></footer>
</body></html>`
	all := Dedup(Extract(page, "https://www.a.com/", "a.com", model.PageHome))
	Match(all)
	byURL := map[string]model.Link{}
	for _, l := range all {
		byURL[l.URLNormalized] = l
	}
	if hasType(byURL["https://www.a.com/plans/team"], model.PageTeam) {
		t.Error("product-menu team matched")
	}
	if hasType(byURL["https://www.a.com/company"], model.PageAbout) {
		t.Error("body company matched about")
	}
	if m, ok := byURL["mailto:hi@a.com"]; !ok || m.IsInternal {
		t.Error("mailto internal")
	}
	if _, ok := byURL["https://x.org"]; !ok {
		t.Error("utm not stripped")
	}
	sel := Select(all, "https://www.a.com/")
	if got := sel[model.PageContact]; len(got) != 1 || got[0] != "https://www.a.com/contact" {
		t.Errorf("contact %v", got)
	}
	if got := sel[model.PageTeam]; len(got) != 1 || got[0] != "https://www.a.com/our-team" {
		t.Errorf("team %v", got)
	}
	if got := sel[model.PageProducts]; len(got) != 2 {
		t.Errorf("products %v", got)
	}
}

func TestTieBreak(t *testing.T) {
	all := []model.Link{
		{URLNormalized: "https://a.com/pricing-plans", IsInternal: true, Region: model.RegionBody},
		{URLNormalized: "https://a.com/pricing", IsInternal: true, Region: model.RegionBody},
	}
	Match(all)
	if got := Select(all, "https://a.com")[model.PagePricing]; len(got) != 1 || got[0] != "https://a.com/pricing" {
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
	all := Dedup(Extract(page, "https://a.com/", "a.com", model.PageHome))
	Match(all)
	got := Select(all, "https://a.com/")[model.PageProducts]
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
	all := []model.Link{
		{URLNormalized: "https://a.com/privacy", AnchorText: "Privacy", IsInternal: true, Region: model.RegionFooter},
		{URLNormalized: "https://a.com/legal", AnchorText: "Legal", IsInternal: true, Region: model.RegionFooter},
		{URLNormalized: "https://a.com/security", AnchorText: "Security", IsInternal: true, Region: model.RegionFooter},
	}
	Match(all)
	if got := Select(all, "https://a.com")[model.PageTrust]; len(got) != 1 || got[0] != "https://a.com/security" {
		t.Errorf("trust %v", got)
	}
}

func TestExternalSitemap(t *testing.T) {
	all := []model.Link{
		{URLNormalized: "https://other.com/pricing", IsInternal: false, Region: model.RegionSitemap},
	}
	Match(all)
	if len(all[0].MatchedPageTypes) != 0 {
		t.Errorf("external sitemap matched %v", all[0].MatchedPageTypes)
	}
}

func TestSitemapImageLoc(t *testing.T) {
	body := `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">
<url>
<loc>https://www.cerdanyolactiva.cat/barcelona-moon-team/</loc>
<lastmod>2011-08-02T10:00:00+00:00</lastmod>
<image:image><image:loc>https://www.cerdanyolactiva.cat/wp-content/uploads/2011/08/moon.jpg</image:loc></image:image>
</url>
</urlset>`
	urls, indexes, lastmod := SitemapURLs(body)
	if len(urls) != 1 || urls[0] != "https://www.cerdanyolactiva.cat/barcelona-moon-team/" || len(indexes) != 0 {
		t.Fatalf("urls %v indexes %v", urls, indexes)
	}
	if lastmod[urls[0]] != "2011-08-02T10:00:00+00:00" {
		t.Errorf("lastmod %v", lastmod)
	}
}

func TestSelectReviewsAndNews(t *testing.T) {
	page := `<html><body><header><nav><a href="/testimonials">Testimonials</a><a href="/news">News</a><a href="/newsletter">Newsletter</a></nav></header>
<main><a href="/news/acme-acquires-beta">Acme acquires Beta</a><a href="/avis-legal">Avis légal</a></main></body></html>`
	all := Dedup(Extract(page, "https://www.a.com/", "a.com", model.PageHome))
	Match(all)
	selection := Select(all, "https://www.a.com/")
	if got := selection[model.PageReviews]; len(got) != 1 || got[0] != "https://www.a.com/testimonials" {
		t.Errorf("reviews: %v", got)
	}
	if got := selection[model.PageNews]; len(got) != 1 || got[0] != "https://www.a.com/news" {
		t.Errorf("news: %v", got)
	}
}
