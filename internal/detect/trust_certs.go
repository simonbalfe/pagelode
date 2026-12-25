package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

type certRule struct {
	Name  string
	Text  gatedRegexp
	Badge *regexp.Regexp
}

var (
	claimRules    = map[string]bool{"GDPR": true, "CCPA": true}
	legalBasis    = regexp.MustCompile(`legal obligation|lawful basis|legal basis|\barticles? \d|\bart\. ?\d|\bsection \d`)
	thirdParty    = regexp.MustCompile(`third[- ]part(y|ies)|\bprocessors?\b|data cent(er|re)s?|\bhosted (in|on|by|with)\b|\b(hosting|cloud|payment) (providers?|partners?)\b`)
	badgeNoise    = regexp.MustCompile(`wordpress|woocommerce|plugin|cookie`)
	exampleLead   = regexp.MustCompile(`(?:such as|like|e\.g\.|for example|including standards|como|tales como|seperti|wie z\.\s?b\.|comme)\s*$`)
	claimSubject  = regexp.MustCompile(`^[\s-]*(?:compliant|compliance|ready|aligned|compatible|konform|conforme?)?\s*(?:tools?|software|solutions?|services|providers?|partners?|vendors?|suppliers?|plugins?|apps?|platforms?)\b`)
	urlToken      = regexp.MustCompile(`://|\bwww\.|[\pL\pN]#|[\pL\pN]\.[\pL]{2,}/`)
	processorLead = regexp.MustCompile(`(?:processors?|suppliers?|vendors?|partners?|providers?|verwerker\pL*|leveranciers?|auftragsverarbeit\pL*)\s+(?:\pL+\s+){0,3}?(?:who|that|which|die|welche)\b[^.!?]{0,60}$`)
	userRights    = regexp.MustCompile(`^[^.!?]{0,40}\b(?:you|data subjects?|users?|gebruikers?|betroffenen?|utilisateurs?|usuarios?|utenti|utente)\b[^.!?]{0,60}\b(?:rights?|recht\pL*|droits?|derechos?|diritt\pL*)\b`)
	rightsBefore  = regexp.MustCompile(`\b(?:rights?\s+(?:to|of)|recht\s+(?:op|auf)|droits?\s+(?:de|d)|derechos?\s+(?:de|a)|diritt\pL*\s+(?:di|a))\b[^.!?]*$`)
	requiredLead  = regexp.MustCompile(`\b(?:must|should|needs? to|have to|has to|are required to|is required to|in order to)(?:\s+also)?(?:\s+be)?(?:\s+fully)?\s*$`)
	articleAfter  = regexp.MustCompile(`^[\s,()]*(?:article|art\.?|artikel|articolo|artículo|section)\s*\d`)
	certService   = regexp.MustCompile(`^[^.!?]{0,30}\b(?:hardening|implementation|consult\pL*|training|courses?|formation|readiness|gap analysis|lead auditor|awareness)\b`)
)

func claimNotLegalBasis(text string, start int, end int) bool {
	return certAccept(text, start, end) && !legalBasis.MatchString(text[start:end]) && !claimSubject.MatchString(text[end:min(end+40, len(text))]) && !processorLead.MatchString(text[max(start-80, 0):start]) && !userRights.MatchString(text[end:min(end+120, len(text))]) && !rightsBefore.MatchString(text[sentenceStart(text, start):start]) && !requiredLead.MatchString(text[max(start-30, 0):start]) && !articleAfter.MatchString(text[end:min(end+30, len(text))])
}

func certAccept(text string, start int, end int) bool {
	return notAspirational(text, start, end) && notQuestion(text, start, end) && !exampleLead.MatchString(text[max(start-30, 0):start]) && !insideURL(text, start) && !certService.MatchString(text[end:min(end+60, len(text))])
}

func sentenceStart(text string, start int) int {
	return strings.LastIndexAny(text[max(start-200, 0):start], ".!?") + 1 + max(start-200, 0)
}

func insideURL(text string, start int) bool {
	from := strings.LastIndexAny(text[:start], " \t\n(<[\"'") + 1
	token := text[from:start]
	return urlToken.MatchString(token)
}

func thirdPartyCert(text string, pattern gatedRegexp) bool {
	for _, location := range pattern.FindAllStringIndex(text, -1) {
		if thirdParty.MatchString(sentenceAround(text, location[0], location[1])) {
			return true
		}
	}
	return false
}

func sentenceAround(text string, start int, end int) string {
	from := max(start-200, 0)
	from += strings.LastIndexAny(text[from:start], ".!?") + 1
	to := min(end+200, len(text))
	if stop := strings.IndexAny(text[end:to], ".!?"); stop >= 0 {
		to = end + stop
	}
	return text[from:to]
}

const (
	complianceLead = `comply|complies|complying|meet(?:s|ing)? (?:the |our |all )?(?:requirements|obligations) (?:of|under)|(?:our|its) obligations under|complian(?:ce|t) (?:with|to)|in accordance with|in accordance, [^.!?]{0,40}with|in line with|conform(?:s|ing|ity|ément)? (?:to|with|au|aux)|adher(?:e|es|ing) to|abide by|pursuant to|` +
		`konform|entspricht|entsprechen|gemäß|gemaess|im einklang mit|in übereinstimmung mit|auf grundlage|auf basis|nach maßgabe|` +
		`conforme|conformément|conformité|respect du|dans le respect|en vertu du|` +
		`cumple|cumplen|cumpliendo|cumplimiento|de conformidad con|conforme al|` +
		`nel rispetto|rispettando|rispetta|rispettano|in conformità|conformemente|` +
		`supports|supporting|lawful(?:ly)? (?:by|under)|` +
		`voldoet|voldoen|in overeenstemming met|overeenkomstig|conform|` +
		`i enlighet med|i överensstämmelse med|uppfyller|följer|i samsvar med|i henhold til|overholder|i overensstemmelse med|efterlever|opfylder|noudattaa|vastaa`
	gdprTerm = `gdpr|dsgvo|rgpd|avg|general data protection regulations?|(?:regulation|regolamento|reglamento|règlement|verordnung|verordening|forordning)\s*\((?:eu|ue)\)\s*(?:n[°o.]*\s*)?2016/679|datenschutz-?grundverordnung|règlement général sur la protection des données|reglamento general de protección de datos|algemene verordening gegevensbescherming|dataskyddsförordningen|databeskyttelsesforordningen|personvernforordningen|tietosuoja-asetus`
	ccpaTerm = `ccpa|california consumer privacy act`
)

func claimExpression(lead string, term string, suffix string) string {
	return `(?:^|[^\pL\pN])(?P<word>(?:` + lead + `)[^.!?]{0,160}?(?:^|[^\pL\pN])(?:` + term + `)(?:$|[^\pL\pN])|(?:` + term + `)[\s-](?:` + suffix + `))`
}

var certRules = []certRule{
	{"SOC1", gated(`\b(?P<word>soc(?:[\s-]?1|[\s-]i)(?:\s+type\s+(?:1|2|i|ii))?)(?:$|[^\pL\pN])`), regexp.MustCompile(`\bsoc\s?1\b`)},
	{"SOC2", gated(`\b(?P<word>soc(?:[\s-]?2|[\s-]ii)(?:\s+type\s+(?:1|2|i|ii))?)(?:$|[^\pL\pN])`), regexp.MustCompile(`\b(soc\s?2|aicpa)\b`)},
	{"ISO27001", gated(`\biso(/iec)?[\s-]?27001\b`), regexp.MustCompile(`\biso\s?(iec\s?)?27001\b`)},
	{"ISO27701", gated(`\biso(/iec)?[\s-]?27701\b`), regexp.MustCompile(`\biso\s?(iec\s?)?27701\b`)},
	{"ISO9001", gated(`\biso[\s-]?9001\b`), regexp.MustCompile(`\biso\s?9001\b`)},
	{"HIPAA", gated(`\bhipaa[\s-]compliant\b|\bhipaa[\s-]certified\b|\bcompliant with hipaa\b`), regexp.MustCompile(`\bhipaa\b`)},
	{"GDPR", gated(claimExpression(complianceLead, gdprTerm, `compliant|compliance|ready|konform|conforme?|aligned|proof|compatible`)), regexp.MustCompile(`\bgdpr\b`)},
	{"CCPA", gated(claimExpression(`(?:fully |is |are )?compliant with`, ccpaTerm, `compliant|aligned`)), nil},
	{"PCI_DSS", gated(`\bpci[\s-]dss[\s-](?:compliant|compliance|certified|certification|level\s?[1-4]|validated)\b|\bpci[\s-](?:compliant|certified)\b|\b(?:complian(?:t|ce)|comply|complies|conform\w*)\s+(?:with|to)\s+(?:the\s+)?pci\b`), regexp.MustCompile(`\bpci\b`)},
	{"FEDRAMP", gated(`\bfedramp\b`), regexp.MustCompile(`\bfedramp\b`)},
	{"HITRUST", gated(`\bhitrust\b`), regexp.MustCompile(`\bhitrust\b`)},
	{"CSA_STAR", gated(`\bcsa[\s-]star\b`), regexp.MustCompile(`\bcsa\s?star\b`)},
	{"STATERAMP", gated(`\bstateramp\b`), regexp.MustCompile(`\bstateramp\b`)},
	{"CYBER_ESSENTIALS", gated(`\bcyber essentials\b`), regexp.MustCompile(`\bcyber\s?essentials\b`)},
}

var (
	soc1Badge = regexp.MustCompile(`\bsoc\s?1\b`)
	soc2Badge = regexp.MustCompile(`\bsoc\s?2\b`)
)

type certScan struct {
	found    map[string]bool
	proofs   []model.Proof
	badgeHit bool
}

func detectCertifications(snapshot model.Snapshot, findings *Findings) {
	scan := certScan{found: map[string]bool{}}
	for _, page := range sitePages(snapshot, model.PageHome, model.PageAbout, model.PagePricing, model.PageProducts, model.PageTrust) {
		claims := normalize(page.Markdown)
		scan.text(pageText(page), foldedPageText(page), claims, textmatch.Fold(claims), pageURL(page))
		scan.badges(page)
	}
	if len(scan.found) == 0 {
		return
	}
	var certs []string
	for _, rule := range certRules {
		if scan.found[rule.Name] {
			certs = append(certs, rule.Name)
		}
	}
	confidence, method := model.ConfidenceMedium, model.MethodText
	if scan.badgeHit {
		confidence, method = model.ConfidenceHigh, model.MethodCode
	}
	findings.Set(Finding{Attribute: "certs", Value: certs, Confidence: confidence, Method: method, Evidence: scan.proofs})
}

func (s *certScan) text(text string, folded string, claims string, foldedClaims string, url string) {
	for _, rule := range certRules {
		if s.found[rule.Name] {
			continue
		}
		source, sourceFolded, accept := text, folded, certAccept
		if claimRules[rule.Name] {
			source, sourceFolded, accept = claims, foldedClaims, claimNotLegalBasis
		}
		hit, ok := findWhereFolded(source, sourceFolded, rule.Text, accept)
		if ok && !claimRules[rule.Name] && thirdPartyCert(source, rule.Text) {
			continue
		}
		if ok {
			s.found[rule.Name] = true
			s.proofs = append(s.proofs, hitProof("certs.text", url, hit))
		}
	}
}

func (s *certScan) badges(page model.Page) {
	for _, item := range badges(page) {
		if badgeNoise.MatchString(item.Text+" "+item.Src) || len(strings.Fields(item.Text)) > 16 {
			continue
		}
		for _, rule := range certRules {
			if s.found[rule.Name] || !certBadge(rule, item.Text) {
				continue
			}
			s.found[rule.Name] = true
			s.badgeHit = true
			s.proofs = append(s.proofs, proof("certs.badge", pageURL(page), "badge: "+item.Text+" "+item.Src, certBadgeMatch(rule, item.Text)))
		}
	}
}

func certBadge(rule certRule, text string) bool {
	if !rule.Text.MatchString(text) && (rule.Badge == nil || !rule.Badge.MatchString(text)) {
		return false
	}
	return rule.Name != "SOC2" || !soc1Badge.MatchString(text) || soc2Badge.MatchString(text)
}

func certBadgeMatch(rule certRule, text string) string {
	if found := rule.Text.FindString(text); found != "" {
		return found
	}
	if rule.Badge != nil {
		return rule.Badge.FindString(text)
	}
	return ""
}
