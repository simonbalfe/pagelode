package crawl

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/model"
)

const antibotAttribute = "has_antibot_software"

func antibotSignatures(doc fetch.Document) []signal {
	return antibotSignaturesWithBody(doc, lowerHTML(doc))
}

func antibotSignaturesWithBody(doc fetch.Document, body string) []signal {
	found := antibotHeaderSignals(doc.Headers)
	found = append(found, antibotCookieSignals(doc)...)
	return append(found, antibotHTMLSignals(body)...)
}

func antibotHeaderSignals(headers map[string]string) []signal {
	var found []signal
	for name, value := range headers {
		name = strings.ToLower(name)
		for _, vendor := range fetch.AntiBotSignals() {
			for _, marker := range vendor.Headers {
				if marker.Matches(name, value) {
					found = append(found, signal{vendor.Vendor, "header " + name + ": " + value, "header", name + ": " + value})
				}
			}
		}
	}
	return found
}

func antibotCookieSignals(doc fetch.Document) []signal {
	var found []signal
	for _, cookie := range cookieNames(doc) {
		for _, vendor := range fetch.AntiBotSignals() {
			for _, marker := range vendor.Cookies {
				if marker.Matches(cookie) {
					found = append(found, signal{vendor.Vendor, "cookie " + cookie, "cookie", cookie})
				}
			}
		}
	}
	return found
}

func antibotHTMLSignals(body string) []signal {
	var found []signal
	for _, vendor := range fetch.AntiBotSignals() {
		for _, marker := range vendor.HTML {
			if strings.Contains(body, marker) {
				found = append(found, signal{vendor.Vendor, "html " + marker, "html", marker})
			}
		}
	}
	return found
}

func (r *run) antibot(home *homeFetches) {
	var found finding
	for _, result := range []challengeResult{home.finalChallenge, home.plainChallenge, home.renderedChallenge} {
		if result.found {
			found.add(result.vendor, model.Proof{URL: r.site.FinalURL, Snippet: "state=" + result.state + ": " + result.detail, Rule: "antibot.challenge_" + result.state, Matched: result.detail})
		}
	}
	for _, doc := range home.docs() {
		found.addSignals("antibot", r.site.FinalURL, antibotSignatures(doc))
	}
	if len(found.proofs) == 0 {
		r.site.HasAntibot = new(false)
		r.addEvidence(antibotAttribute, model.ConfidenceHigh, model.Proof{URL: r.site.FinalURL, Snippet: "no bot-management signatures or challenge", Rule: "antibot.none"})
		return
	}
	if found.vendor == "" {
		found.vendor = "unknown"
	}
	r.site.HasAntibot = new(true)
	r.site.AntibotVendor = found.vendor
	r.addEvidence(antibotAttribute, model.ConfidenceHigh, found.capped()...)
}

func (r *run) crawledAntibot(crawled []built) {
	if r.site.HasAntibot == nil || *r.site.HasAntibot {
		return
	}
	var found finding
	for _, page := range crawled {
		found.addSignals("antibot", page.page.FinalURL, antibotSignatures(storedDocument(page.page)))
	}
	if len(found.proofs) == 0 {
		return
	}
	r.site.HasAntibot = new(true)
	r.site.AntibotVendor = found.vendor
	r.replaceEvidence(evidence(antibotAttribute, model.ConfidenceHigh, found.capped()))
}

func storedDocument(page model.Page) fetch.Document {
	doc := fetch.Document{StatusCode: page.HTTPStatus, HTML: page.HTML, Headers: page.ResponseHeaders}
	for _, name := range page.Cookies {
		doc.Session.Cookies = append(doc.Session.Cookies, fetch.Cookie{Name: name})
	}
	return doc
}

func (r *run) replaceEvidence(replacement model.Evidence) {
	for i := range r.site.Evidence {
		if r.site.Evidence[i].Attribute == replacement.Attribute {
			r.site.Evidence[i] = replacement
			return
		}
	}
	r.site.Evidence = append(r.site.Evidence, replacement)
}
