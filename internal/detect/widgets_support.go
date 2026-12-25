package detect

import (
	"encoding/hex"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

const cloudflareEmailMarker = "/cdn-cgi/l/email-protection#"

var ticketRule = linkRule{
	name:    "support_ticket",
	urls:    regexp.MustCompile(`/(requests|tickets)/new\b|\bsubmit-a-(ticket|request)\b|\.zendesk\.com/hc/[^?#]*requests|\.freshdesk\.com/support/tickets|\bdesk\.zoho\.[a-z.]+/portal|\.zohodesk\.com|\.atlassian\.net/servicedesk|\.happyfox\.com|\.kayako\.com`),
	anchors: words("submit a ticket", "open a ticket", "raise a ticket", "create a ticket", "support ticket", "submit a request", "submit a support request"),
}

var (
	writtenEmail     = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9._%+-]*@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	notContactEmail  = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|svg|webp)$|@(example\.|sentry|.*\.sentry\.|.*wixpress\.com$)`)
	contactTextPages = []string{model.PageContact, model.PageHome, model.PageAbout, model.PageOffices}

	supportPhoneLabelSource = `(?i)(?:^|[^\pL\pN])(?:telephone|téléphone|teléfono|telefono|telefone|telefoon|telefonnummer|telefon|tel|tél|tlf|tlfn|tfn|fon|phone|mobile|mobil|handy|mob|cell|gsm|puh|puhelin|office|reception|hotline|call(?:\s+us)?|appelez(?:-nous)?|ring(?:\s+oss)?|[tp]\s*:|电话|電話)(?:\s*(?:number|no\.?|nr\.?|nummer|numéro|#))?[\s.:：]*(\+?\(?\d[\d\s().\-/]{5,20}\d)`
	supportPhoneLabelled    = regexp.MustCompile(supportPhoneLabelSource)
	supportPhoneGate        = textmatch.MustCompile(supportPhoneLabelSource)
	nationalPhone           = regexp.MustCompile(`(?:^|[^\pL\pN+(.,/-])(0\d(?:[ .]\d{2}){4}|\d{2}(?: \d{2}){3}|0\d{2,4}[ .-]\d{3,4}(?:[ .-]\d{3,4})?)(?:$|[^\pL\pN.,/-])`)
	notSupportPhone         = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:vat|reg(?:istration)?|company|kvk|siret|siren|org\.?\s?nr|orgnr|iban|ein|abn|acn|nif|cif|steuer|isbn|fax|telefax)[^\pL]*$`)
)

func textChannels(snapshot model.Snapshot, findings *Findings, channels *listTally) {
	if phone, ok := findings.Get("hq_phone"); ok && phone.Value != nil && len(phone.Evidence) > 0 {
		evidence := phone.Evidence[0]
		channels.add("phone", model.ConfidenceMedium, model.MethodDerived, proof("support_channels.hq_phone", evidence.URL, "hq_phone: "+evidence.Snippet, evidence.Matched))
	}
	for _, page := range sitePages(snapshot, contactTextPages...) {
		for _, address := range writtenEmail.FindAllString(page.Markdown, -1) {
			if !notContactEmail.MatchString(address) {
				channels.add("email", model.ConfidenceMedium, model.MethodText, proof("support_channels.email_text", pageURL(page), address, address))
				break
			}
		}
	}
}

func supportPhoneCandidates(text string) []phoneCandidate {
	text = strings.ReplaceAll(typography.Replace(text), "\u00ad", "")
	var found []phoneCandidate
	if supportPhoneGate.MayMatch(textmatch.Fold(text)) {
		found = textPhones(text, supportPhoneLabelled, phoneFromLabel, false)
	}
	found = append(found, textPhones(text, unlabelledPhone, phoneFromShape, false)...)
	return append(found, textPhones(text, nationalPhone, phoneFromShape, false)...)
}

func phoneTextChannels(snapshot model.Snapshot, channels *listTally) {
	pages := sitePages(snapshot, contactTextPages...)
	expected := expectedPhoneRegions(snapshot, pages)
	for _, page := range pages {
		regions := append(slices.Clone(expected), pageLanguageRegion(page))
		for _, candidate := range supportPhoneCandidates(blockText(document(page).Find("body"))) {
			if notSupportPhone.MatchString(candidate.context) {
				continue
			}
			if _, matched, ok := resolvePhone(candidate.raw, regions); ok {
				channels.add("phone", model.ConfidenceMedium, model.MethodText, proof("support_channels.phone_text", pageURL(page), strings.TrimSpace(candidate.context+" "+matched), matched))
				break
			}
		}
	}
}

func cloudflareEmail(encoded string) (string, bool) {
	data, err := hex.DecodeString(encoded)
	if err != nil || len(data) < 2 {
		return "", false
	}
	key := data[0]
	decoded := make([]byte, len(data)-1)
	for i, value := range data[1:] {
		decoded[i] = value ^ key
	}
	address := string(decoded)
	return address, writtenEmail.MatchString(address)
}

func cloudflareEmails(snapshot model.Snapshot, channels *listTally) {
	for _, page := range sitePages(snapshot, contactTextPages...) {
		document(page).Find("[data-cfemail]").EachWithBreak(func(_ int, element *goquery.Selection) bool {
			encoded := element.AttrOr("data-cfemail", "")
			address, ok := cloudflareEmail(encoded)
			if !ok {
				return true
			}
			channels.add("email", model.ConfidenceMedium, model.MethodCode, proof("support_channels.cloudflare_email", pageURL(page), address, encoded))
			return false
		})
	}
}

func deriveSupportChannels(snapshot model.Snapshot, findings *Findings) {
	var channels listTally
	domain := companyDomain(snapshot)
	for _, link := range snapshot.Links {
		lower := strings.ToLower(link.HrefRaw)
		switch {
		case strings.HasPrefix(lower, "tel:"):
			channels.add("phone", model.ConfidenceHigh, model.MethodLink, linkProof(link, "support_channels.tel_link", link.HrefRaw))
		case strings.HasPrefix(lower, "mailto:"):
			channels.add("email", model.ConfidenceHigh, model.MethodLink, linkProof(link, "support_channels.mailto_link", link.HrefRaw))
		case strings.Contains(lower, cloudflareEmailMarker):
			if _, ok := cloudflareEmail(link.HrefRaw[strings.Index(lower, cloudflareEmailMarker)+len(cloudflareEmailMarker):]); ok {
				channels.add("email", model.ConfidenceHigh, model.MethodLink, linkProof(link, "support_channels.cloudflare_email_link", link.HrefRaw))
			}
		}
		if confidence, hit, ok := ticketRule.match(link, domain); ok {
			channels.add("ticket", confidence, model.MethodLink, ticketRule.proof(link, hit))
		}
	}
	textChannels(snapshot, findings, &channels)
	cloudflareEmails(snapshot, &channels)
	phoneTextChannels(snapshot, &channels)
	if chat, ok := findings.Get("has_chat"); ok && isTrue(chat.Value) && len(chat.Evidence) > 0 {
		evidence := chat.Evidence[0]
		channels.add("chat", chat.Confidence, model.MethodDerived, proof("support_channels.chat_widget", evidence.URL, "has_chat: "+evidence.Snippet, evidence.Matched))
	}
	channels.set(findings, "support_channels")
}
