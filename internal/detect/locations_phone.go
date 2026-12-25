package detect

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nyaruka/phonenumbers"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

const (
	phoneDefaultRegion  = "US"
	phoneContextBytes   = 40
	phoneMaxProofs      = 3
	phoneRejected       = -1000
	phoneRepeatBonus    = 5
	phoneRepeatCap      = 15
	phoneFooterBonus    = 5
	phoneCountryBonus   = 10
	phoneTollFreeOffset = -3
	labelledPhoneSource = `(?i)(?:^|[^\pL\pN])(?:telephone|téléphone|teléfono|telefono|telefone|telefoon|telefonnummer|telefon|tel|tél|fon|phone|ph|mobile|mob|cell|gsm|call(?:\s+us)?(?:\s+now)?(?:\s+(?:at|on))?|(?:phone\s+)?number\s+is|appelez(?:-nous)?(?:\s+\pL+){0,2}\s+au|chiam\pL*\s+al|rufen\s+sie\s+uns\s+an|fixo|tlf|puhelin|电话|電話|[tp]\s*:)(?:\s*(?:number|no\.?|#))?[\s.:：]*(\+?\(?\d[\d\s().\-/]{5,20}\d)`
)

type phoneSource struct {
	rule       string
	score      int
	confidence model.Confidence
	method     model.Method
}

type phoneLabel struct {
	pattern *regexp.Regexp
	score   int
}

type phoneCandidate struct {
	raw     string
	context string
	source  phoneSource
	footer  bool
}

type phoneHit struct {
	phoneCandidate
	number *phonenumbers.PhoneNumber
	e164   string
	page   model.Page
	score  int
}

var (
	phoneFromJSONLD       = phoneSource{"phone.jsonld", 40, model.ConfidenceHigh, model.MethodCode}
	phoneFromContactPoint = phoneSource{"phone.jsonld_contact_point", 30, model.ConfidenceHigh, model.MethodCode}
	phoneFromMicrodata    = phoneSource{"phone.microdata", 30, model.ConfidenceMedium, model.MethodCode}
	phoneFromTelLink      = phoneSource{"phone.tel_link", 25, model.ConfidenceMedium, model.MethodLink}
	phoneFromLabel        = phoneSource{"phone.labelled_text", 15, model.ConfidenceMedium, model.MethodText}
	phoneFromShape        = phoneSource{"phone.unlabelled_text", 5, model.ConfidenceLow, model.MethodText}
	phoneFromHomeShape    = phoneSource{"phone.unlabelled_text", 0, model.ConfidenceLow, model.MethodText}

	labelledPhone     = regexp.MustCompile(labelledPhoneSource)
	labelledPhoneGate = textmatch.MustCompile(labelledPhoneSource)
	unlabelledPhone   = regexp.MustCompile(`(\+\d[\d\s().\-/]{6,18}\d|\(\d{2,5}\)\s?\d[\d\s.\-]{4,12}\d|\b\d{3}[-.]\d{3}[-.]\d{4}\b)`)
	trunkPhone        = regexp.MustCompile(`(?:^|[^\d+\-/.])((?:0\d{1,4}[\s/.\-]?\d{2,4}[\s.\-]?\d{2,4}(?:[\s.\-]?\d{2,4})?)|(?:1[\-.\s]\d{3}[\-.\s]\d{3}[\-.\s]\d{4}))(?:$|[^\d\-/.])`)
	phoneFaxSuffix    = regexp.MustCompile(`(?i)^\s*[(/-]\s*fax\b`)
	phoneDeniedScope  = regexp.MustCompile(`(?i)schema\.org/(person|product|review|event|jobposting)`)

	phoneLabels = []phoneLabel{
		{words("fax", "telefax", "facsimile", "f:"), phoneRejected},
		{words("main", "main line", "head office", "headquarters", "hq", "switchboard", "corporate", "reception", "office"), 20},
		{words("sales", "new business"), -5},
		{words("support", "customer service", "customer care", "service", "help desk", "helpdesk", "technical"), -15},
		{words("careers", "recruitment", "press", "media", "investor", "investors", "billing", "accounts", "emergency", "claims", "complaints", "after hours", "hotline", "helpline", "crisis", "whatsapp", "sms", "text us"), -25},
	}
	phonePageScores = []struct {
		pageType string
		score    int
	}{{model.PageContact, 15}, {model.PageHome, 10}, {model.PageOffices, 5}, {model.PageAbout, 5}}
	phoneLanguageRegions = map[string]string{"en": phoneDefaultRegion, "es": "ES", "ca": "ES", "fr": "FR", "de": "DE", "it": "IT", "nl": "NL", "pl": "PL", "pt": "PT", "ru": "RU", "sv": "SE", "tr": "TR", "ja": "JP", "ko": "KR", "zh": "CN", "da": "DK", "nb": "NO", "nn": "NO", "no": "NO", "fi": "FI", "cs": "CZ", "el": "GR", "he": "IL", "hu": "HU", "ro": "RO", "id": "ID"}
	phoneGenericTLDs     = map[string]bool{"ai": true, "am": true, "cc": true, "co": true, "fm": true, "gg": true, "gl": true, "io": true, "la": true, "ly": true, "me": true, "sh": true, "so": true, "to": true, "tv": true}
	phoneCountryNames    = map[string]string{"usa": "US", "united states": "US", "united states of america": "US", "uk": "GB", "united kingdom": "GB", "great britain": "GB", "canada": "CA", "australia": "AU", "ireland": "IE", "germany": "DE", "france": "FR", "spain": "ES", "italy": "IT", "netherlands": "NL",
		"england": "GB", "scotland": "GB", "wales": "GB", "deutschland": "DE", "österreich": "AT", "austria": "AT", "schweiz": "CH", "suisse": "CH", "switzerland": "CH", "italia": "IT", "españa": "ES", "nederland": "NL", "belgium": "BE", "belgique": "BE", "belgië": "BE", "portugal": "PT", "brasil": "BR", "brazil": "BR", "méxico": "MX", "mexico": "MX", "india": "IN", "china": "CN", "中国": "CN", "new zealand": "NZ", "south africa": "ZA", "singapore": "SG", "sweden": "SE", "sverige": "SE", "norway": "NO", "norge": "NO", "denmark": "DK", "danmark": "DK", "poland": "PL", "polska": "PL", "česká republika": "CZ", "czech republic": "CZ", "greece": "GR", "israel": "IL", "turkey": "TR", "türkiye": "TR", "japan": "JP", "indonesia": "ID", "malaysia": "MY", "philippines": "PH", "argentina": "AR", "chile": "CL", "colombia": "CO", "peru": "PE"}
	phoneCountryText = regexp.MustCompile(`(?i)(?:^|[^\pL])(united kingdom|great britain|england|scotland|wales|uk|deutschland|germany|österreich|austria|schweiz|suisse|switzerland|italia|italy|españa|spain|france|nederland|netherlands|belgium|belgique|belgië|portugal|brasil|brazil|méxico|mexico|india|china|中国|new zealand|south africa|singapore|sweden|sverige|norway|norge|denmark|danmark|poland|polska|česká republika|czech republic|greece|israel|turkey|türkiye|japan|indonesia|malaysia|philippines|argentina|chile|colombia|peru|ireland|canada|australia)(?:$|[^\pL])`)
)

func detectHQPhone(snapshot model.Snapshot, findings *Findings) {
	pages := sitePages(snapshot, model.PageContact, model.PageOffices, model.PageHome, model.PageAbout)
	expected := expectedPhoneRegions(snapshot, pages)
	hits := phoneHits(pages, expected)
	if len(hits) == 0 {
		return
	}
	winner := bestPhone(hits)
	findings.Set(Finding{
		Attribute:  "hq_phone",
		Value:      winner[0].e164,
		Confidence: phoneConfidence(winner[0]),
		Method:     winner[0].source.method,
		Evidence:   phoneProofs(winner),
	})
}

func phoneHits(pages []model.Page, expected []string) []phoneHit {
	var hits []phoneHit
	for _, page := range pages {
		regions := append(slices.Clone(expected), pageLanguageRegion(page))
		for _, candidate := range pagePhoneCandidates(page) {
			number, matched, ok := resolvePhone(candidate.raw, regions)
			if !ok {
				continue
			}
			candidate.raw = matched
			hit := phoneHit{phoneCandidate: candidate, number: number, e164: phonenumbers.Format(number, phonenumbers.E164), page: page}
			hit.score = scorePhone(hit, expected)
			if hit.score > phoneRejected/2 {
				hits = append(hits, hit)
			}
		}
	}
	return hits
}

func pagePhoneCandidates(page model.Page) []phoneCandidate {
	candidates := jsonLDPhones(page)
	candidates = append(candidates, microdataPhones(page)...)
	candidates = append(candidates, telLinkPhones(page)...)
	candidates = append(candidates, textPhones(blockText(document(page).Find("body")), labelledPhone, phoneFromLabel, false)...)
	return append(candidates, unlabelledPhones(page)...)
}

func jsonLDPhones(page model.Page) []phoneCandidate {
	var found []phoneCandidate
	ldWalk(page, func(object map[string]any, denied bool) {
		if denied {
			return
		}
		source, context := phoneFromJSONLD, ""
		if ldIs(object, "ContactPoint") {
			source, context = phoneFromContactPoint, ldString(object["contactType"])
		}
		for _, raw := range ldStrings(object["telephone"]) {
			found = append(found, phoneCandidate{raw: raw, context: context, source: source})
		}
	})
	return found
}

func microdataPhones(page model.Page) []phoneCandidate {
	var found []phoneCandidate
	document(page).Find(`[itemprop="telephone"]`).Each(func(_ int, selection *goquery.Selection) {
		if phoneDeniedScope.MatchString(selection.Closest("[itemscope]").AttrOr("itemtype", "")) {
			return
		}
		raw := selection.AttrOr("content", blockText(selection))
		found = append(found, phoneCandidate{raw: raw, context: phoneTextBefore(selection), source: phoneFromMicrodata, footer: inFooter(selection)})
	})
	return found
}

func telLinkPhones(page model.Page) []phoneCandidate {
	var found []phoneCandidate
	document(page).Find("a[href]").Each(func(_ int, selection *goquery.Selection) {
		raw, ok := telNumber(selection.AttrOr("href", ""))
		if !ok {
			return
		}
		found = append(found, phoneCandidate{raw: raw, context: phoneTextBefore(selection) + " " + blockText(selection), source: phoneFromTelLink, footer: inFooter(selection)})
	})
	return found
}

func telNumber(href string) (string, bool) {
	raw := strings.TrimSpace(href)
	lower := strings.ToLower(raw)
	for _, scheme := range []string{"tel:", "callto:"} {
		if !strings.HasPrefix(lower, scheme) {
			continue
		}
		number, err := url.PathUnescape(raw[len(scheme):])
		if err != nil {
			number = raw[len(scheme):]
		}
		number = strings.TrimSpace(number)
		return number, number != ""
	}
	return "", false
}

func unlabelledPhones(page model.Page) []phoneCandidate {
	if hasAnyType(page, []string{model.PageContact, model.PageOffices}) {
		return append(textPhones(blockText(document(page).Find("body")), unlabelledPhone, phoneFromShape, false), textPhones(blockText(document(page).Find("body")), trunkPhone, phoneFromShape, false)...)
	}
	if hasType(page, model.PageHome) {
		body := blockText(document(page).Find("body"))
		found := append(textPhones(blockText(document(page).Find("footer, [role=contentinfo]")), unlabelledPhone, phoneFromShape, true), textPhones(body, unlabelledPhone, phoneFromHomeShape, false)...)
		return append(found, textPhones(body, trunkPhone, phoneFromHomeShape, false)...)
	}
	return textPhones(blockText(document(page).Find("footer, [role=contentinfo]")), unlabelledPhone, phoneFromShape, true)
}

func textPhones(raw string, pattern *regexp.Regexp, source phoneSource, footer bool) []phoneCandidate {
	text := strings.ReplaceAll(typography.Replace(raw), "\u00ad", "")
	if pattern == labelledPhone && !labelledPhoneGate.MayMatch(textmatch.Fold(text)) {
		return nil
	}
	var found []phoneCandidate
	for _, match := range pattern.FindAllStringSubmatchIndex(text, -1) {
		context := afterLastDigit(tailOf(text[:match[2]], phoneContextBytes))
		if suffix := text[match[3]:min(match[3]+12, len(text))]; phoneFaxSuffix.MatchString(suffix) {
			context += " fax"
		}
		found = append(found, phoneCandidate{raw: text[match[2]:match[3]], context: context, source: source, footer: footer})
	}
	return found
}

func phoneTextBefore(selection *goquery.Selection) string {
	parentText := blockText(selection.Parent())
	if own := blockText(selection); own != "" {
		if at := strings.LastIndex(parentText, own); at >= 0 {
			parentText = parentText[:at]
		}
	}
	if strings.TrimSpace(parentText) == "" {
		parentText = blockText(selection.Parent().Prev())
	}
	return afterLastDigit(tailOf(typography.Replace(parentText), phoneContextBytes))
}

func tailOf(text string, limit int) string {
	from := max(len(text)-limit, 0)
	for from > 0 && !utf8Start(text[from]) {
		from--
	}
	return text[from:]
}

func afterLastDigit(text string) string {
	return text[strings.LastIndexAny(text, "0123456789")+1:]
}

func resolvePhone(raw string, regions []string) (*phonenumbers.PhoneNumber, string, bool) {
	for candidate := strings.TrimSpace(raw); candidate != ""; candidate = dropLastToken(candidate) {
		for _, region := range regions {
			if number, err := phonenumbers.Parse(candidate, region); err == nil && usablePhone(number) {
				return number, candidate, true
			}
		}
	}
	return nil, "", false
}

func dropLastToken(text string) string {
	at := strings.LastIndexAny(text, " \t")
	if at < 0 {
		return ""
	}
	return strings.TrimSpace(text[:at])
}

func usablePhone(number *phonenumbers.PhoneNumber) bool {
	if region := phonenumbers.GetRegionCodeForNumber(number); region == "" || !phonenumbers.IsValidNumber(number) {
		return false
	}
	return phonenumbers.GetNumberType(number) != phonenumbers.PREMIUM_RATE && !fakePhone(number)
}

func fakePhone(number *phonenumbers.PhoneNumber) bool {
	digits := phonenumbers.GetNationalSignificantNumber(number)
	distinct := map[rune]bool{}
	for _, digit := range digits {
		distinct[digit] = true
	}
	if len(distinct) <= 2 || strings.Contains(digits, "123456789") || strings.Contains(digits, "987654321") {
		return true
	}
	return number.GetCountryCode() == 1 && len(digits) == 10 && digits[3:6] == "555"
}

func scorePhone(hit phoneHit, expected []string) int {
	score := hit.source.score + phonePageScore(hit.page) + phoneLabelScore(hit.context)
	if hit.footer {
		score += phoneFooterBonus
	}
	if phonenumbers.GetNumberType(hit.number) == phonenumbers.TOLL_FREE {
		score += phoneTollFreeOffset
	}
	if len(expected) > 0 {
		if slices.Contains(expected, phonenumbers.GetRegionCodeForNumber(hit.number)) {
			score += phoneCountryBonus
		} else {
			score -= phoneCountryBonus
		}
	}
	return score
}

func phonePageScore(page model.Page) int {
	for _, entry := range phonePageScores {
		if hasType(page, entry.pageType) {
			return entry.score
		}
	}
	return 0
}

func phoneLabelScore(context string) int {
	score, latest := 0, -1
	for _, label := range phoneLabels {
		matches := label.pattern.FindAllStringIndex(context, -1)
		if len(matches) == 0 {
			continue
		}
		if at := matches[len(matches)-1][0]; at > latest {
			score, latest = label.score, at
		}
	}
	return score
}

func bestPhone(hits []phoneHit) []phoneHit {
	groups := map[string][]phoneHit{}
	for _, hit := range hits {
		groups[hit.e164] = append(groups[hit.e164], hit)
	}
	var winner []phoneHit
	bestScore := 0
	for e164, group := range groups {
		slices.SortStableFunc(group, func(a, b phoneHit) int { return b.score - a.score })
		score := group[0].score + min(phoneRepeatBonus*(distinctPhonePages(group)-1), phoneRepeatCap)
		if winner == nil || score > bestScore || (score == bestScore && e164 < winner[0].e164) {
			winner, bestScore = group, score
		}
	}
	return winner
}

func distinctPhonePages(group []phoneHit) int {
	pages := map[string]bool{}
	for _, hit := range group {
		pages[cacheKey(hit.page)] = true
	}
	return len(pages)
}

func phoneConfidence(hit phoneHit) model.Confidence {
	if hit.source.confidence == model.ConfidenceHigh && phoneLabelScore(hit.context) < 0 {
		return model.ConfidenceMedium
	}
	return hit.source.confidence
}

func phoneProofs(group []phoneHit) []model.Proof {
	var proofs []model.Proof
	seen := map[string]bool{}
	for _, hit := range group {
		key := cacheKey(hit.page)
		if seen[key] || len(proofs) == phoneMaxProofs {
			continue
		}
		seen[key] = true
		evidence := onPage(proof(hit.source.rule, pageURL(hit.page), strings.TrimSpace(hit.context+" "+hit.raw), hit.raw), hit.page)
		if hit.footer {
			evidence.Region = model.RegionFooter
		}
		proofs = append(proofs, evidence)
	}
	return proofs
}

func expectedPhoneRegions(snapshot model.Snapshot, pages []model.Page) []string {
	var regions []string
	for _, page := range pages {
		ldWalk(page, func(object map[string]any, denied bool) {
			if !denied && ldIs(object, "PostalAddress") {
				regions = appendPhoneRegion(regions, countryRegion(ldString(object["addressCountry"])))
			}
		})
	}
	regions = appendPhoneRegion(regions, domainRegion(snapshot))
	for _, page := range pages {
		if hasAnyType(page, []string{model.PageContact, model.PageHome}) {
			for _, match := range phoneCountryText.FindAllStringSubmatch(blockText(document(page).Find("footer, [role=contentinfo], address")), -1) {
				regions = appendPhoneRegion(regions, countryRegion(match[1]))
			}
		}
	}
	return regions
}

func appendPhoneRegion(regions []string, region string) []string {
	if region == "" || slices.Contains(regions, region) {
		return regions
	}
	return append(regions, region)
}

func countryRegion(country string) string {
	trimmed := strings.ToLower(strings.TrimSpace(country))
	if region, ok := phoneCountryNames[trimmed]; ok {
		return region
	}
	return knownPhoneRegion(trimmed)
}

func domainRegion(snapshot model.Snapshot) string {
	domain := snapshot.Site.FinalDomain
	if domain == "" {
		domain = hostOf(snapshot.Site.Website)
	}
	tld := domain[strings.LastIndex(domain, ".")+1:]
	if phoneGenericTLDs[strings.ToLower(tld)] {
		return ""
	}
	return countryRegion(tld)
}

func pageLanguageRegion(page model.Page) string {
	language, region, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(document(page).Find("html").AttrOr("lang", ""), "_", "-")), "-")
	if known := countryRegion(region); known != "" {
		return known
	}
	if language == "" {
		return phoneDefaultRegion
	}
	return phoneLanguageRegions[language]
}

func knownPhoneRegion(code string) string {
	if len(code) != 2 {
		return ""
	}
	region := strings.ToUpper(code)
	if phonenumbers.GetCountryCodeForRegion(region) == 0 {
		return ""
	}
	return region
}
