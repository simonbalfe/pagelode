package site

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/abadojack/whatlanggo"
	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/textmatch"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

var (
	cookieWords      = textmatch.MustCompile(`(?i)\bcookies?\b`)
	consentButtons   = regexp.MustCompile(`(?i)\b(?:accept|allow|reject|decline|agree|preferences|manage|settings|got it|ok|okay|dismiss|deny)\b`)
	linkInBioDomains = []string{"linktr.ee", "linkin.bio", "lnk.bio", "beacons.ai", "bio.link", "taplink.cc", "campsite.bio", "linkpop.com", "solo.to", "hoo.be"}
)

const cookieSelectors = `#onetrust-consent-sdk,#onetrust-banner-sdk,#CybotCookiebotDialog,#usercentrics-root,#didomi-host,#cookie-law-info-bar,#cmplz-cookiebanner-container,#termly-code-snippet-support,#hs-eu-cookie-confirmation,#truste-consent-track,#qc-cmp2-container,.cc-window,.cky-consent-container,.osano-cm-window,.iubenda-cs-container,.klaro,.cookie-notice,.cookie-banner,.cookie-consent,.cookie-bar,.cookies-banner,.gdpr-banner,[id*=cookie-banner],[class*=cookie-banner],[id*=cookie-consent],[class*=cookie-consent],[id*=cookie-notice],[class*=cookie-notice],[id*=cookiebanner],[class*=cookiebanner],[aria-label*=cookie],[aria-label*=Cookie]`

type parsed struct {
	doc   *goquery.Document
	text  string
	words int
	title string
	h1    string
	lang  string
}

func parse(raw string) parsed {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		doc = goquery.NewDocumentFromNode(&html.Node{Type: html.DocumentNode})
	}
	result := parsed{doc: doc}
	result.title = collapse(doc.Find("title").First().Text())
	result.h1 = collapse(doc.Find("h1").First().Text())
	if lang, ok := doc.Find("html").First().Attr("lang"); ok {
		result.lang = primaryLanguage(lang)
	}
	result.text = visibleText(doc)
	result.words = len(strings.Fields(result.text))
	return result
}

func collapse(value string) string {
	value = strings.ReplaceAll(value, "\u00a0", " ")
	var builder strings.Builder
	builder.Grow(len(value))
	pendingSpace := false
	for index := 0; index < len(value); index++ {
		character := value[index]
		if asciiSpace(character) {
			pendingSpace = true
			continue
		}
		if pendingSpace && builder.Len() > 0 {
			builder.WriteByte(' ')
		}
		pendingSpace = false
		builder.WriteByte(character)
	}
	return strings.TrimSpace(builder.String())
}

func asciiSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n' || character == '\f' || character == '\r'
}

func visibleText(doc *goquery.Document) string {
	body := doc.Find("body").First()
	if body.Length() == 0 {
		body = doc.Selection
	}
	clone := body.Clone()
	clone.Find("script,style,noscript,svg,template,iframe").Remove()
	stripCookieBanners(clone)
	return collapse(textWithSpaces(clone))
}

func textWithSpaces(selection *goquery.Selection) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node == nil {
			return
		}
		if node.Type == html.TextNode {
			builder.WriteString(node.Data)
			builder.WriteByte(' ')
			return
		}
		if node.Type == html.ElementNode && node.Data == "img" {
			for _, attr := range node.Attr {
				if attr.Key == "alt" && strings.TrimSpace(attr.Val) != "" {
					builder.WriteString(attr.Val)
					builder.WriteByte(' ')
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for _, node := range selection.Nodes {
		walk(node)
	}
	return builder.String()
}

func stripCookieBanners(selection *goquery.Selection) {
	selection.Find(cookieSelectors).Each(func(_ int, candidate *goquery.Selection) {
		if protectedNode(candidate) || len(candidate.Text()) > 3000 {
			return
		}
		candidate.Remove()
	})
	if !cookieWords.MayMatch(textmatch.Fold(selection.Text())) {
		return
	}
	candidates := selection.Find("div,section,aside,dialog,form,p")
	for index := candidates.Length() - 1; index >= 0; index-- {
		candidate := candidates.Eq(index)
		if protectedNode(candidate) || candidate.Nodes[0].Parent == nil {
			continue
		}
		if consentBanner(candidate) {
			candidate.Remove()
		}
	}
}

func consentBanner(candidate *goquery.Selection) bool {
	raw := candidate.Text()
	if !cookieWords.MayMatch(textmatch.Fold(raw)) {
		return false
	}
	text := collapse(raw)
	if text == "" || len(text) > 800 || !cookieWords.MatchString(text, textmatch.Fold(text)) {
		return false
	}
	buttons := false
	candidate.Find("button,a,[role=button],input[type=button],input[type=submit]").EachWithBreak(func(_ int, button *goquery.Selection) bool {
		label := collapse(button.Text())
		if label == "" {
			label, _ = button.Attr("value")
		}
		buttons = consentButtons.MatchString(label) && len(strings.Fields(label)) <= 4
		return !buttons
	})
	return buttons
}

func protectedNode(selection *goquery.Selection) bool {
	switch goquery.NodeName(selection) {
	case "html", "body", "main", "header", "footer", "nav", "article":
		return true
	}
	return false
}

func primaryLanguage(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.IndexAny(value, "-_"); index >= 0 {
		value = value[:index]
	}
	return value
}

func detectLanguage(page parsed) string {
	if page.lang != "" {
		return page.lang
	}
	if page.words < 20 {
		return ""
	}
	info := whatlanggo.Detect(page.text)
	if code := info.Lang.Iso6391(); code != "" {
		return code
	}
	return info.Lang.Iso6393()
}

func emptyMount(doc *goquery.Document) (string, bool) {
	found := ""
	doc.Find("#root,#app,#__next").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		clone := selection.Clone()
		clone.Find("script,style,noscript,svg,template").Remove()
		if collapse(clone.Text()) == "" && clone.Find("img,video,canvas,iframe").Length() == 0 {
			id, _ := selection.Attr("id")
			found = "#" + id
			return false
		}
		return true
	})
	return found, found != ""
}

func noscriptJS(doc *goquery.Document) (string, bool) {
	text := ""
	doc.Find("noscript").Each(func(_ int, selection *goquery.Selection) {
		text += " " + selection.Text()
	})
	if match := fetch.NoscriptRequiresJS(text); match != "" {
		return match, true
	}
	return "", false
}

func englishCandidates(home parsed, homeURL string) []string {
	var english, fallback []string
	home.doc.Find(`link[hreflang][href]`).Each(func(_ int, selection *goquery.Selection) {
		rel, _ := selection.Attr("rel")
		if !slices.Contains(strings.Fields(strings.ToLower(rel)), "alternate") {
			return
		}
		hreflang, _ := selection.Attr("hreflang")
		href, _ := selection.Attr("href")
		resolved, ok := normalize(href, homeURL)
		if !ok {
			return
		}
		switch lang := strings.ToLower(strings.TrimSpace(hreflang)); {
		case strings.HasPrefix(lang, "en"):
			english = append(english, resolved)
		case lang == "x-default":
			fallback = append(fallback, resolved)
		}
	})
	var result []string
	for _, candidate := range append(append(english, fallback...), origin(homeURL)+"/en/") {
		if !slices.Contains(result, candidate) {
			result = append(result, candidate)
		}
	}
	return result
}

func softNotFound(page parsed) bool {
	for _, value := range []string{page.title, page.h1} {
		value = strings.ToLower(value)
		if strings.Contains(value, "not found") || strings.Contains(value, "404") {
			return true
		}
	}
	return false
}

func normalize(raw, base string) (string, bool) {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	if base != "" {
		baseURL, err := url.Parse(base)
		if err != nil {
			return "", false
		}
		ref = baseURL.ResolveReference(ref)
	}
	ref.Scheme = strings.ToLower(ref.Scheme)
	if (ref.Scheme != "http" && ref.Scheme != "https") || ref.Host == "" {
		return "", false
	}
	ref.Host = strings.ToLower(ref.Host)
	ref.Fragment = ""
	ref.RawFragment = ""
	ref.User = nil
	return ref.String(), true
}

func registeredDomain(host string) string {
	host = strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), "."), "www.")
	if host == "" {
		return ""
	}
	if domain, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return domain
	}
	return host
}

func hostname(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

func origin(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

func relatedRedirect(inputHost, finalURL string, page parsed) (bool, string) {
	inputDomain := registeredDomain(inputHost)
	key := alphanumeric(firstLabel(inputDomain))
	if len(key) < 3 {
		return true, "input domain name " + inputDomain + " too short to compare"
	}
	final, err := url.Parse(finalURL)
	if err != nil {
		return true, "final URL unparseable"
	}
	finalHost := strings.ToLower(final.Hostname())
	finalKey := alphanumeric(firstLabel(registeredDomain(finalHost)))
	if len(finalKey) >= 4 && strings.Contains(key, finalKey) {
		return true, "final domain " + finalHost + " is part of " + inputDomain
	}

	siteName, _ := page.doc.Find(`meta[property="og:site_name"]`).First().Attr("content")
	appName, _ := page.doc.Find(`meta[name="application-name"]`).First().Attr("content")
	sources := []struct{ name, value string }{
		{"final host", finalHost},
		{"final path", final.Path},
		{"title", page.title},
		{"og:site_name", siteName},
		{"application-name", appName},
		{"h1", page.h1},
	}
	for _, source := range sources {
		if strings.Contains(alphanumeric(source.value), key) {
			return true, source.name + " \"" + source.value + "\" contains " + key
		}
	}

	linkBack := ""
	page.doc.Find("a[href],link[href]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		href, _ := selection.Attr("href")
		target, err := url.Parse(strings.TrimSpace(href))
		if err != nil || target.Hostname() == "" {
			return true
		}
		if registeredDomain(target.Hostname()) == inputDomain {
			linkBack = href
			return false
		}
		return true
	})
	if linkBack != "" {
		return true, "final page links back to " + linkBack
	}
	return false, "no mention of " + key + " in final host, path, title, og:site_name, application-name, h1, or links"
}

func linkInBioHost(finalURL string) bool {
	parsed, err := url.Parse(finalURL)
	if err != nil {
		return false
	}
	domain := registeredDomain(strings.ToLower(parsed.Hostname()))
	return slices.Contains(linkInBioDomains, domain)
}

func firstLabel(domain string) string {
	label, _, _ := strings.Cut(domain, ".")
	return label
}

func alphanumeric(value string) string {
	value = strings.ReplaceAll(strings.ToLower(value), "&", "and")
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}
