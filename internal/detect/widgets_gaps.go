package detect

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var contactFormVendors = []string{
	"js.hsforms.net", "hsforms.com", "embed.typeform.com", "jotform.com", "formstack.com", "wpforms", "wpcf7",
	"gform_wrapper", "cognitoforms.com", "tally.so/embed", "ninja-forms", "fluentform", "forms.zohopublic",
	"wufoo.com", "123formbuilder", "paperform.co", "formspree.io", "getform.io", "docs.google.com/forms",
}

func deriveWebsiteGaps(snapshot model.Snapshot, findings *Findings) {
	homes := sitePages(snapshot, model.PageHome)
	if len(homes) == 0 {
		return
	}
	url := pageURL(homes[0])
	var gaps listTally
	addGap := func(gap string, at string, snippet string) {
		gaps.add(gap, model.ConfidenceMedium, model.MethodDerived, proof("website_gaps."+gap, at, snippet, ""))
	}
	if !findings.True("has_booking_calendar") {
		addGap("no_booking", url, "no booking or scheduling tool found on the crawled pages")
	}
	if !findings.True("has_chat") {
		addGap("no_chat", url, "no live chat widget found on the crawled pages")
	}
	if !hasContactForm(sitePages(snapshot, model.PageContact, model.PageHome)) {
		addGap("no_contact_form", url, "no form with a message field or form vendor on the contact or home page")
	}
	if !hasViewport(homes) {
		addGap("no_mobile_viewport", url, `no <meta name="viewport"> on the home page`)
	}
	if final := snapshot.Site.FinalURL; final != "" && !strings.HasPrefix(strings.ToLower(final), "https://") {
		addGap("no_https", final, "final URL is not https: "+final)
	}
	gaps.set(findings, "website_gaps")
}

func hasContactForm(pages []model.Page) bool {
	for _, page := range pages {
		if document(page).Find("form textarea").Length() > 0 {
			return true
		}
		corpus := codeCorpus(page)
		for _, vendor := range contactFormVendors {
			if strings.Contains(corpus, vendor) {
				return true
			}
		}
	}
	return false
}

func hasViewport(pages []model.Page) bool {
	for _, page := range pages {
		found := false
		document(page).Find("meta[name]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
			found = strings.EqualFold(selection.AttrOr("name", ""), "viewport")
			return !found
		})
		if found {
			return true
		}
	}
	return false
}
