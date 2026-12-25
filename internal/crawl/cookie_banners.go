package crawl

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

var (
	cookieWords    = textmatch.MustCompile(`(?i)\bcookies?\b`)
	consentButtons = regexp.MustCompile(`(?i)\b(?:accept|allow|reject|decline|agree|preferences|manage|settings|got it|ok|okay|dismiss|deny)\b`)
)

const cookieSelectors = `#onetrust-consent-sdk,#onetrust-banner-sdk,#CybotCookiebotDialog,#usercentrics-root,#didomi-host,#cookie-law-info-bar,#cmplz-cookiebanner-container,#termly-code-snippet-support,#hs-eu-cookie-confirmation,#truste-consent-track,#qc-cmp2-container,.cc-window,.cky-consent-container,.osano-cm-window,.iubenda-cs-container,.klaro,.cookie-notice,.cookie-banner,.cookie-consent,.cookie-bar,.cookies-banner,.gdpr-banner,[id*=cookie-banner],[class*=cookie-banner],[id*=cookie-consent],[class*=cookie-consent],[id*=cookie-notice],[class*=cookie-notice],[id*=cookiebanner],[class*=cookiebanner],[aria-label*=cookie],[aria-label*=Cookie]`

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
