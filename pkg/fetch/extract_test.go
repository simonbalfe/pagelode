package fetch

import (
	"fmt"
	"strings"
	"testing"
)

func TestHTML(t *testing.T) {
	t.Parallel()

	raw := `<html><head><title>Example</title><meta name="description" content="A useful page"></head><body><nav>Skip me</nav><main><h1>Example heading</h1><p>` + strings.Repeat("Readable article sentence. ", 20) + `</p><a href="/about">About</a><a href="https://other.example/path">Other</a></main></body></html>`
	result, err := ExtractHTML(raw, "https://example.com/page", ModeAuto)
	if err != nil {
		t.Fatalf("HTML() error = %v", err)
	}
	if !strings.Contains(result.Content, "Example heading") {
		t.Errorf("HTML() content does not contain heading: %q", result.Content)
	}
	if strings.Contains(result.Content, "Skip me") {
		t.Errorf("HTML() content retained navigation: %q", result.Content)
	}
	if len(result.Links) != 1 || result.Links[0] != "https://example.com/about" {
		t.Errorf("HTML() links = %v, want same-site about link", result.Links)
	}
}

func repeated(sentence string, count int) string {
	return strings.Repeat(sentence+" ", count)
}

func TestAutoModeKeepsContentOutsideTheReadableArticle(t *testing.T) {
	t.Parallel()

	raw := `<html><body><nav>Site menu</nav><main><article><h1>Deep dive</h1><p>` + repeated("The article body carries most of the text on this page.", 30) + `</p></article><figure><figcaption>Harbour at dawn, photographed in 1911</figcaption></figure><ol class="references"><li>Smith, Harbour Records, 1912</li></ol></main><aside>Related links</aside></body></html>`
	auto, err := ExtractHTML(raw, "https://example.com/post", ModeAuto)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	for _, want := range []string{"Deep dive", "most of the text", "Harbour at dawn", "Harbour Records"} {
		if !strings.Contains(auto.Content, want) {
			t.Errorf("auto content lost %q", want)
		}
	}
	for _, unwanted := range []string{"Site menu", "Related links"} {
		if strings.Contains(auto.Content, unwanted) {
			t.Errorf("auto content kept boilerplate %q", unwanted)
		}
	}
	article, err := ExtractHTML(raw, "https://example.com/post", ModeArticle)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if strings.Contains(article.Content, "Harbour Records") {
		t.Errorf("article mode kept the references; the fixture no longer exercises content Readability drops")
	}
}

func TestAutoModeFallsBackToTheArticleWhenCleaningRemovesIt(t *testing.T) {
	t.Parallel()

	raw := `<html><body><header><h1>Local encyclopedia</h1><p>` + repeated("The whole introduction lives inside the page header on this site.", 8) + `</p></header><div><p>Short note.</p></div></body></html>`
	auto, err := ExtractHTML(raw, "https://example.com/", ModeAuto)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if !strings.Contains(auto.Content, "inside the page header") {
		t.Errorf("auto content lost the article that cleaning removed: %q", auto.Content)
	}
}

func TestCleanedPageKeepsContentThatOnlyLooksLikeChrome(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		body     string
		want     string
		unwanted string
	}{
		{name: "article header", body: `<header>Site banner</header><article><header><h1>Story title</h1><p>By A. Writer</p></header><p>Story text.</p></article>`, want: "By A. Writer", unwanted: "Site banner"},
		{name: "page-wrapping form", body: `<form action="/postback"><div>` + repeated("Server-rendered page content wrapped in one form element.", 12) + `</div></form><form><input name="q"><button>Search</button></form>`, want: "Server-rendered page content", unwanted: "Search"},
		{name: "collapsed section", body: `<main><div hidden="until-found">Collapsed but searchable section</div><div hidden>Template copy</div></main>`, want: "Collapsed but searchable section", unwanted: "Template copy"},
		{name: "described image", body: `<main><p>Gallery</p><img src="/a.jpg" alt="Lighthouse at dusk"><img src="/pixel.gif"></main>`, want: "Lighthouse at dusk", unwanted: "pixel.gif"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			result, err := ExtractHTML(`<html><body>`+test.body+`</body></html>`, "https://example.com/", ModeFull)
			if err != nil {
				t.Fatalf("ExtractHTML() error = %v", err)
			}
			if !strings.Contains(result.Content, test.want) {
				t.Errorf("content lost %q: %q", test.want, result.Content)
			}
			if strings.Contains(result.Content, test.unwanted) {
				t.Errorf("content kept %q: %q", test.unwanted, result.Content)
			}
		})
	}
}

func TestAutoModeKeepsEveryItemOnAListingPage(t *testing.T) {
	t.Parallel()

	var items strings.Builder
	for index := 1; index <= 40; index++ {
		items.WriteString(fmt.Sprintf(`<li><a href="/story/%d">Headline number %d about something</a> and a short summary</li>`, index, index))
	}
	raw := `<html><body><main><section><h2>Featured</h2><p>` + repeated("One long promotional paragraph that Readability mistakes for the article.", 6) + `</p></section><ul>` + items.String() + `</ul></main></body></html>`

	auto, err := ExtractHTML(raw, "https://example.com/", ModeAuto)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	for _, want := range []string{"Headline number 1 ", "Headline number 20 ", "Headline number 40 "} {
		if !strings.Contains(auto.Content, want) {
			t.Errorf("auto content lost %q", want)
		}
	}
	article, err := ExtractHTML(raw, "https://example.com/", ModeArticle)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if strings.Contains(article.Content, "Headline number 40 ") {
		t.Errorf("article mode returned the whole listing; the fixture no longer exercises the article-only path")
	}
}

func TestConsentDialogsAreNotMistakenForTheArticle(t *testing.T) {
	t.Parallel()

	var items strings.Builder
	for index := 1; index <= 12; index++ {
		items.WriteString(fmt.Sprintf(`<li><a href="/product/%d">Product %d</a> with a short blurb</li>`, index, index))
	}
	dialog := `<div role="dialog" aria-modal="true"><h2>Your Privacy Settings</h2><p>` + repeated("We use cookies and similar technologies to personalise content and measure advertising.", 6) + `</p></div>`
	raw := `<html><body>` + dialog + `<main><ul>` + items.String() + `</ul></main></body></html>`

	result, err := ExtractHTML(raw, "https://example.com/", ModeAuto)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if strings.Contains(result.Content, "Privacy Settings") || strings.Contains(result.Content, "cookies") {
		t.Errorf("content contains the consent dialog: %q", result.Content)
	}
	if !strings.Contains(result.Content, "Product 12") {
		t.Errorf("content lost the page items: %q", result.Content)
	}
}

func TestLargeAriaHiddenRegionsStayWhileDecorationsGo(t *testing.T) {
	t.Parallel()

	raw := `<html><body><main><span aria-hidden="true">decorative chevron</span><div aria-hidden="true"><h2>Interactive story</h2><p>` + repeated("The whole story is wrapped in an aria-hidden container by the page framework.", 6) + `</p></div></main></body></html>`

	result, err := ExtractHTML(raw, "https://example.com/story", ModeFull)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if !strings.Contains(result.Content, "The whole story is wrapped") {
		t.Errorf("content lost the aria-hidden story: %q", result.Content)
	}
	if strings.Contains(result.Content, "decorative chevron") {
		t.Errorf("content kept the decoration: %q", result.Content)
	}
}

func TestRelativeAndFragmentLinksResolveAgainstThePageURL(t *testing.T) {
	t.Parallel()

	raw := `<html><body><article><h1>Reference</h1><p>` + repeated("A reference paragraph with enough words to be accepted as the article body.", 6) + `<a href="#cite_note-1">[1]</a> <a href="/other">Other page</a> <a href="https://elsewhere.example/x">External</a></p></article></body></html>`

	for _, mode := range []Mode{ModeArticle, ModeFull} {
		result, err := ExtractHTML(raw, "https://example.com/wiki/Page", mode)
		if err != nil {
			t.Fatalf("ExtractHTML(%s) error = %v", mode, err)
		}
		for _, want := range []string{"(https://example.com/wiki/Page#cite_note-1)", "(https://example.com/other)", "(https://elsewhere.example/x)"} {
			if !strings.Contains(result.Content, want) {
				t.Errorf("%s content is missing link target %q:\n%s", mode, want, result.Content)
			}
		}
		if strings.Contains(result.Content, "http://https") {
			t.Errorf("%s content contains a mangled link:\n%s", mode, result.Content)
		}
	}
}

func TestTablesKeepTheirStructure(t *testing.T) {
	t.Parallel()

	raw := `<html><body><article><h1>Specs</h1><p>` + repeated("Intro text that makes the article long enough for extraction to accept it.", 6) + `</p><table><thead><tr><th>Name</th><th>Size</th></tr></thead><tbody><tr><td>alpha</td><td>10</td></tr><tr><td>beta</td><td>20</td></tr></tbody></table></article></body></html>`
	result, err := ExtractHTML(raw, "https://example.com/specs", ModeAuto)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if !strings.Contains(result.Content, "| Name | Size |") || !strings.Contains(result.Content, "| alpha | 10 |") {
		t.Errorf("table was flattened:\n%s", result.Content)
	}
}

func TestParseModeRejectsUnknownModes(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]Mode{"": ModeAuto, "auto": ModeAuto, "article": ModeArticle, "full": ModeFull} {
		got, err := ParseMode(value)
		if err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v; want %q", value, got, err, want)
		}
	}
	if _, err := ParseMode("everything"); err == nil {
		t.Error("ParseMode accepted an unknown mode")
	}
}

func TestContactsOutsideTheMainContentSurviveCleaning(t *testing.T) {
	t.Parallel()

	raw := `<html><body><header><a href="tel:+1-555-201-0000">Call us</a></header><article><h1>Career and technical education</h1><p>` + repeated("Programs prepare students for skilled work after graduation.", 20) + `</p><p>Main office 555-201-1111</p></article>` +
		`<aside><h3>Program office</h3><div class="f-contact">555-201-2222</div></aside>` +
		`<footer><section><h2>District Office</h2><p><span>Phone: <a href="tel:555-201-3333">555-201-3333</a></span></p><a href="mailto:Office@District.org">Email</a></section></footer></body></html>`
	for _, mode := range []Mode{ModeAuto, ModeFull} {
		result, err := ExtractHTML(raw, "https://district.org/cte", mode)
		if err != nil {
			t.Fatalf("ExtractHTML(%s) error = %v", mode, err)
		}
		for _, want := range []string{"Program office: 555-201-2222", "District Office Phone: 555-201-3333 Email Office@District.org", "Call us +1-555-201-0000"} {
			if !strings.Contains(result.Content, want) {
				t.Errorf("ExtractHTML(%s) lost contact %q:\n%s", mode, want, result.Content)
			}
		}
		if count := strings.Count(result.Content, "555-201-1111"); count != 1 {
			t.Errorf("ExtractHTML(%s) repeated a contact already in the content %d times", mode, count)
		}
	}

	article, err := ExtractHTML(raw, "https://district.org/cte", ModeArticle)
	if err != nil {
		t.Fatalf("ExtractHTML(article) error = %v", err)
	}
	if strings.Contains(article.Content, contactsHeading) {
		t.Errorf("article mode appended contacts:\n%s", article.Content)
	}
}

func TestFullModeKeepsAPageWrappedInOneForm(t *testing.T) {
	t.Parallel()

	raw := `<html><body><form id="aspnetForm" action="/Contact.aspx" method="post"><input type="hidden" name="__VIEWSTATE"><h1>Public Works</h1><p>` + repeated("Crews maintain streets, water, and parks.", 10) + `</p></form><form action="/search"><input name="q"><button>Search</button></form></body></html>`
	result, err := ExtractHTML(raw, "https://city.gov/Contact.aspx", ModeFull)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if !strings.Contains(result.Content, "Crews maintain streets") {
		t.Errorf("full mode dropped the form-wrapped page:\n%s", result.Content)
	}
	if strings.Contains(result.Content, "Search") {
		t.Errorf("full mode kept a small search form:\n%s", result.Content)
	}
}

func TestCloudflareProtectedEmailsAreDecoded(t *testing.T) {
	t.Parallel()

	encoded := cloudflareEncode(0x42, "jane.doe@district.org")
	raw := `<html><body><main><h1>Staff</h1><p>Jane Doe <a href="/cdn-cgi/l/email-protection#` + encoded + `"><span class="__cf_email__" data-cfemail="` + encoded + `">[email&#160;protected]</span></a></p><p>` + repeated("Staff list for the district office.", 10) + `</p></main></body></html>`
	result, err := ExtractHTML(raw, "https://district.org/staff", ModeFull)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	if !strings.Contains(result.Content, "[jane.doe@district.org](mailto:jane.doe@district.org)") || strings.Contains(result.Content, "email-protection") {
		t.Errorf("protected email was not decoded:\n%s", result.Content)
	}
	if _, ok := cloudflareEmail("zz"); ok {
		t.Error("cloudflareEmail accepted invalid hex")
	}
}

func cloudflareEncode(key byte, address string) string {
	encoded := fmt.Sprintf("%02x", key)
	for index := range len(address) {
		encoded += fmt.Sprintf("%02x", address[index]^key)
	}
	return encoded
}

func TestScriptAndEntityEncodedEmailsAreDecoded(t *testing.T) {
	t.Parallel()

	entityEncoded := cloudflareEncode(0x17, "&#106;&#111;&#64;&#115;&#100;&#46;&#111;&#114;&#103;")
	raw := `<html><body><main><h1>Staff</h1><p>Valerie Ellers <span id="fsEmail-1"></span></p><script>setTimeout(function(){ insertEmail("fsEmail-1", "gro.dsml", "vsrelle", true); }, 20);</script>` +
		`<p>Jo <a href="/cdn-cgi/l/email-protection#` + entityEncoded + `">Email</a></p><p>` + repeated("Directory of district staff.", 10) + `</p></main></body></html>`
	result, err := ExtractHTML(raw, "https://lmsd.org/staff", ModeFull)
	if err != nil {
		t.Fatalf("ExtractHTML() error = %v", err)
	}
	for _, want := range []string{"mailto:ellersv@lmsd.org", "mailto:jo@sd.org"} {
		if !strings.Contains(result.Content, want) {
			t.Errorf("content lacks %q:\n%s", want, result.Content)
		}
	}
}
