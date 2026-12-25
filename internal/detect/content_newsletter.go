package detect

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	newsletterVendors = signatures(
		"mailchimp", `\blist-manage\.com|\bchimpstatic\.com|\bmc\.us\d+\.list-manage|\bmc4wp|\bmc_embed_signup|\bmailchimp[_-](?:signup|subscribe)`,
		"klaviyo", `\bklaviyo`,
		"substack", `\bsubstack\.com`,
		"convertkit", `\bconvertkit|\bck\.page\b|\bkit\.com/`,
		"beehiiv", `\bbeehiiv`,
		"constant_contact", `\bconstantcontact|\bctctcdn|\bctctusercontent`,
		"omnisend", `\bomnisend`,
		"brevo", `\bsibforms\.com|\bsendinblue|\bbrevo\.com|\bsib-form|\bsib_signup_form`,
		"mailerlite", `\bmailerlite|\bml-embedded|\bml-form-embed`,
		"newsletter plugin", `\btnp-(?:email|subscription|submit)\b|[?&]action=tnp\b`,
		"mailpoet", `\bmailpoet_form|\bmailpoet_subscribe`,
		"mad mimi", `\bmadmimi\.com/signups`,
		"aweber", `\bforms\.aweber\.com|\baweber\.com/scripts/addlead`,
		"getresponse", `\bgetresponse\.com/add_subscriber`,
		"campaign monitor", `\bcreatesend\.com/t/|\bcmail\d+\.com/t/`,
		"emailoctopus", `\bemailoctopus\.com`,
		"acumbamail", `\bacumbamail\.com/newform`,
		"flodesk", `\bflodesk\.com`,
		"moosend", `\bmoosend\.com`,
	)
	newsletterEmbeds = signatures(
		"mailchimp", `\bmc_embed_signup|\bmc4wp-form\b`,
		"klaviyo", `\bklaviyo-form-[a-z0-9]`,
		"brevo", `\bsibforms\.com/serve|\bsib-form-container|\bsendinblue\.com/serve`,
		"mailerlite", `\bml-embedded|\bml-form-embed`,
		"mailpoet", `\bmailpoet_form\b`,
		"newsletter plugin", `\btnp-subscription\b`,
	)
	styleText       = regexp.MustCompile(`<style\b[^>]*>[^<]*`)
	newsletterWords = words(
		"newsletter", "newsletters", "subscribe", "unsubscribe", "stay in the loop", "get updates", "sign up for updates", "join our mailing list", "mailing list",
		"email updates", "e-mail updates", "email list", "sign up for email", "your inbox", "by subscribing",
		"abonnieren", "abonniere",
		"s'abonner", "abonnez-vous", "inscrivez-vous", "lettre d'information", "infolettre",
		"suscribirse", "suscríbete", "suscribete", "boletín", "boletin",
		"iscriviti", "iscrizione", "abbonati",
		"inscreva-se", "assine", "assinar", "boletim",
		"nieuwsbrief", "inschrijven", "abonneren",
		"newslettera", "newsletteru", "newslettery", "zapisz się",
		"odběr novinek", "odebírat novinky",
		"подписаться", "подпишитесь", "рассылка", "рассылку",
	)
	newsletterCJK = regexp.MustCompile(`ニュースレター|メールマガジン|メルマガ|購読`)

	subscribeAction   = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:subscribe|newsletter|nieuwsbrief|infolettre|mailing-?list|optin|opt-in|signups?/)`)
	newsletterPath    = regexp.MustCompile(`^(?:(?:join|our|sign|up|subscribe|to|for|the|get|email)[-_])*(?:newsletter|nieuwsbrief|infolettre|mailing-?list|e-?mail[-_]?(?:updates?[-_]?)?sign[-_]?up)(?:[-_](?:sign|up|signup|subscribe|subscription|anmeldung|inschrijven|inschrijving|abonnieren|registration|register|form|page))*(?:\.[a-z]{2,5})?$`)
	newsletterHosts   = regexp.MustCompile(`(?i)\beepurl\.com/|\blist-manage\.com/subscribe|\bmailchi\.mp/`)
	newsletterAnchors = words(
		"newsletter", "newsletter sign-up", "newsletter signup", "sign up for our newsletter", "subscribe to our newsletter", "join our newsletter",
		"join our mailing list", "join the mailing list", "email updates", "e-mail updates", "sign up for email", "sign up for updates",
		"nieuwsbrief", "infolettre", "newsletter abonnieren", "newsletter anmelden", "inscription newsletter", "suscríbete al boletín",
	)
	notNewsletterAnchor = regexp.MustCompile(`(?i)\b(?:archives?|past|issues?|pdf|read|download|editions?|volume)\b|\d{4}`)
	newsletterMarker    = regexp.MustCompile(`(?i)(?:^|[ _-])(?:newsletter|subscribe|nieuwsbrief|mailing-?list)`)
	newsletterArchive   = regexp.MustCompile(`(?i)archive|/(?:tags?|category|categories|topics?)/|/newsletters/?(?:[?#]|$)`)
)

func (inv inventory) newsletter() {
	result := tally{}
	for _, page := range inv.pages {
		newsletterPage(page, &result)
	}
	for _, link := range inv.snapshot.Links {
		newsletterLink(link, inv.domain, &result)
	}
	result.set(inv.findings, "has_newsletter")
}

func newsletterLink(link model.Link, domain string, result *tally) {
	if contactLink(link) {
		return
	}
	target := linkURL(link)
	if match := newsletterHosts.FindString(target); match != "" {
		result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "newsletter.signup_host", match))
		return
	}
	if !ownLink(link, domain) || strings.HasSuffix(strings.ToLower(linkURLPath(link)), ".pdf") || newsletterArchive.MatchString(target) {
		return
	}
	if segments := pathSegments(target); len(segments) > 0 && newsletterPath.MatchString(segments[len(segments)-1]) {
		result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "newsletter.signup_path", originalCase(link.HrefRaw, segments[len(segments)-1])))
		return
	}
	anchor := linkAnchor(link)
	if anchor == "" || len(strings.Fields(anchor)) > 6 || notNewsletterAnchor.MatchString(anchor) {
		return
	}
	if found, ok := find(link.AnchorText, newsletterAnchors); ok {
		result.add(model.ConfidenceMedium, model.MethodLink, linkProof(link, "newsletter.signup_anchor", found.matched))
	}
}

func originalCase(raw string, lower string) string {
	if index := strings.Index(strings.ToLower(raw), lower); index >= 0 {
		return raw[index : index+len(lower)]
	}
	return lower
}

func newsletterPage(page model.Page, result *tally) {
	target := pageURL(page)
	doc := document(page)
	emailForm := false
	doc.Find("form").Each(func(_ int, form *goquery.Selection) {
		if pageWrapperForm(form) {
			return
		}
		if newsletterForm(form, target, result) {
			emailForm = true
		}
	})
	looseEmailInputs(doc, target, result)
	doc.Find("iframe").Each(func(_ int, frame *goquery.Selection) {
		if source := frame.AttrOr("src", ""); containsBounded(source, "substack.com/embed") {
			result.add(model.ConfidenceHigh, model.MethodCode, proof("newsletter.substack_iframe", target, source, "substack.com/embed"))
		}
	})
	corpus := codeCorpus(page)
	if hits := matchSignatures(styleText.ReplaceAllString(corpus, " "), newsletterEmbeds); len(hits) > 0 {
		result.add(model.ConfidenceHigh, model.MethodCode, proof("newsletter.vendor_embed", target, hits[0].vendor+" embed: "+hits[0].snippet, hits[0].matched))
	}
	if wording, worded := newsletterWording(pageText(page)); worded && containsBounded(corpus, "js.hsforms.net") {
		result.add(model.ConfidenceMedium, model.MethodCode, proof("newsletter.hubspot_form", target, "hubspot form: "+wording.snippet, wording.matched))
	}
	if !emailForm {
		return
	}
	if containsBounded(corpus, "static.klaviyo.com") {
		result.add(model.ConfidenceHigh, model.MethodCode, proof("newsletter.klaviyo_email_form", target, "klaviyo form", "static.klaviyo.com"))
	}
	for _, hit := range pageTechnologies(page) {
		if hit.in("Email") {
			result.add(model.ConfidenceHigh, model.MethodCode, techProof(hit))
		}
	}
}

func newsletterWording(text string) (textHit, bool) {
	if found, ok := find(text, newsletterWords); ok {
		return found, true
	}
	return find(text, newsletterCJK)
}

func newsletterForm(form *goquery.Selection, target string, result *tally) bool {
	emails, others := formInputs(form)
	if emails == 0 {
		return false
	}
	outer, _ := goquery.OuterHtml(form)
	code := strings.ToLower(form.AttrOr("action", "") + " " + outer)
	if hits := matchSignatures(code, newsletterVendors); len(hits) > 0 {
		result.add(model.ConfidenceHigh, model.MethodCode, proof("newsletter.vendor_form", target, hits[0].vendor+": "+hits[0].snippet, hits[0].matched))
		return true
	}
	if action := form.AttrOr("action", ""); subscribeAction.MatchString(action) && form.Find("textarea, input[type=password]").Length() == 0 {
		result.add(model.ConfidenceMedium, model.MethodCode, proof("newsletter.subscribe_action", target, "form action: "+action, strings.TrimLeft(subscribeAction.FindString(action), "/-_.?&=")))
		return true
	}
	if emails != 1 || others > 2 || form.Find("textarea, input[type=password]").Length() > 0 {
		return false
	}
	context := formContext(form)
	if others == 0 && inFooter(form) {
		result.add(model.ConfidenceHigh, model.MethodCode, proof("newsletter.footer_email_form", target, "email-only footer form: "+context, "footer email input"))
		return true
	}
	if found, ok := newsletterWording(context); ok {
		result.add(model.ConfidenceMedium, model.MethodCode, hitProof("newsletter.email_form", target, found))
		return true
	}
	if marker := newsletterMarker.FindString(formMarkup(form)); marker != "" {
		result.add(model.ConfidenceMedium, model.MethodCode, proof("newsletter.form_marker", target, "email form: "+context, strings.TrimLeft(marker, " -_")))
	}
	return true
}

func formMarkup(form *goquery.Selection) string {
	markup := form.AttrOr("id", "") + " " + form.AttrOr("class", "") + " " + form.AttrOr("name", "")
	form.Find("input").Each(func(_ int, input *goquery.Selection) {
		markup += " " + input.AttrOr("id", "") + " " + input.AttrOr("class", "") + " " + input.AttrOr("name", "")
	})
	return markup
}

func looseEmailInputs(doc *goquery.Document, target string, result *tally) {
	doc.Find("input").Each(func(_ int, input *goquery.Selection) {
		if form := input.Closest("form"); !EmailInput(input) || form.Length() > 0 && !pageWrapperForm(form) {
			return
		}
		for parent, depth := input.Parent(), 0; parent.Length() > 0 && depth < 3; parent, depth = parent.Parent(), depth+1 {
			text := normalize(blockText(parent))
			if len(text) > 600 {
				return
			}
			if found, ok := newsletterWording(text + " " + normalize(input.AttrOr("placeholder", ""))); ok {
				result.add(model.ConfidenceMedium, model.MethodCode, hitProof("newsletter.loose_email_input", target, found))
				return
			}
		}
	})
}

func formInputs(form *goquery.Selection) (int, int) {
	emails, others := 0, 0
	form.Find("input, textarea, select").Each(func(_ int, input *goquery.Selection) {
		kind := strings.ToLower(input.AttrOr("type", "text"))
		switch {
		case EmailInput(input):
			emails++
		case kind == "hidden" || kind == "submit" || kind == "button" || kind == "checkbox" || kind == "radio" || kind == "image" || kind == "reset":
		case goquery.NodeName(input) == "input" && strings.HasPrefix(strings.ToLower(input.AttrOr("name", "")), "b_"):
		default:
			others++
		}
	})
	return emails, others
}

func pageWrapperForm(form *goquery.Selection) bool {
	return form.Find("input[name=__VIEWSTATE]").Length() > 0
}

func formContext(form *goquery.Selection) string {
	context := normalize(blockText(form))
	for parent, depth := form.Parent(), 0; parent.Length() > 0 && depth < 3; parent, depth = parent.Parent(), depth+1 {
		text := normalize(blockText(parent))
		if len(text) >= 600 {
			break
		}
		context = text
	}
	return context + " " + normalize(form.Find("[placeholder]").AttrOr("placeholder", "")+" "+form.Find("input[type=submit], button").AttrOr("value", ""))
}

func EmailInput(selection *goquery.Selection) bool {
	kind := strings.ToLower(selection.AttrOr("type", "text"))
	if kind == "email" {
		return true
	}
	if kind != "text" {
		return false
	}
	descriptor := strings.ToLower(selection.AttrOr("name", "") + " " + selection.AttrOr("id", "") + " " + selection.AttrOr("placeholder", "") + " " + selection.AttrOr("autocomplete", ""))
	return strings.Contains(descriptor, "email") || strings.Contains(descriptor, "e-mail")
}

func inFooter(selection *goquery.Selection) bool {
	if selection.Closest("footer, [role=contentinfo]").Length() > 0 {
		return true
	}
	footer := false
	selection.Parents().EachWithBreak(func(_ int, parent *goquery.Selection) bool {
		marker := strings.ToLower(parent.AttrOr("id", "") + " " + parent.AttrOr("class", ""))
		footer = strings.Contains(marker, "footer")
		return !footer
	})
	return footer
}
