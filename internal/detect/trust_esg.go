package detect

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	esgRule = linkRule{
		name:  "esg",
		paths: []string{"/esg", "/sustainability", "/impact", "/corporate-responsibility", "/csr", "/rse", "/developpement-durable", "/nachhaltigkeit", "/duurzaamheid", "/sostenibilita", "/sostenibilidad", "/sustentabilidade", "/hallbarhet", "/green-policy", "/environmental-policy", "/sustainability-policy", "/responsabilidad-social", "/responsabilidade-social", "/umwelt", "/umweltschutz", "/miljo", "/surdurulebilirlik", "/mvo"},
		urls:  regexp.MustCompile(`\bbcorporation\.net|[^/]*/[^?#]*(sustainability[^/?#]*report|esg|impact-report)[^/?#]*\.pdf`),
		anchors: words("esg", "sustainability", "impact report", "corporate responsibility", "social responsibility", "social responsibilities", "environmental policy", "environmental responsibility", "environmental commitment", "environmental stewardship", "environmental sustainability",
			"développement durable", "developpement durable", "responsabilité sociétale", "engagements rse", "nachhaltigkeit", "duurzaamheid", "maatschappelijk verantwoord ondernemen", "sostenibilità", "sostenibilidad", "sustentabilidade", "hållbarhet", "bæredygtighed", "bærekraft",
			"green policy", "sustainability policy", "sustainable development", "our impact", "csr", "rse", "responsabilidad social", "responsabilidade social", "responsabilità sociale", "sürdürülebilirlik", "miljöarbete", "miljøpolitik", "umweltschutz", "umweltpolitik", "engagement sociétal", "duurzaam ondernemen", "mvo"),
	}
	esgHeading       = regexp.MustCompile(`(?i)^#{1,4}\s+(?:[^\n]*[^\pL\pN])?(sustainability|esg|corporate social responsibility|corporate responsibility|social responsibility|environmental policy|développement durable|rse|nachhaltigkeit|duurzaamheid|sostenibilità|sostenibilidad|responsabilidad social|responsabilidade social|sürdürülebilirlik|green policy|sustainability policy)(?:$|[^\pL\pN])`)
	esgLinkedHeading = regexp.MustCompile(`^#{1,4}\s+\[`)
	esgArticlePath   = regexp.MustCompile(`^/(blog|blogs|news|insights|articles|article|posts?|journal|actualites?|aktuelles|noticias|nieuws|press|events?)(/|$)`)
	esgServicePath   = regexp.MustCompile(`(^|/)[^/]*(services?|solutions|consulting|expertise|themes?|courses?|training)[^/]*(/|$)`)
	esgServiceAnchor = regexp.MustCompile(`(?i)\b(esg|sustainability|csr)\s+(services?|solutions|consulting|consultancy|consultants?|advisory|training|courses?|software|platform)\b`)
	bCorpBadge       = regexp.MustCompile(`(?i)\bb[\s-]?corp\b|\bbcorp|\bcertified b corporation\b|\bbcorporation`)
)

func (inv inventory) esg() {
	links := tally{}
	for _, link := range inv.snapshot.Links {
		confidence, hit, ok := esgRule.match(link, inv.domain)
		if !ok || esgServiceLink(link) {
			continue
		}
		links.add(confidence, model.MethodLink, esgRule.proof(link, hit))
	}
	links.set(inv.findings, "has_esg")
	bcorp := inv.bCorp()
	bcorp.set(inv.findings, "has_esg")
	headings := inv.esgHeadings()
	headings.set(inv.findings, "has_esg")
}

func esgServiceLink(link model.Link) bool {
	return esgServiceAnchor.MatchString(link.AnchorText) || esgServicePath.MatchString(linkURLPath(link))
}

func (inv inventory) esgHeadings() tally {
	headings := tally{}
	for _, page := range inv.pages {
		if path := urlPath(pageURL(page)); esgArticlePath.MatchString(path) || esgServicePath.MatchString(path) {
			continue
		}
		for _, line := range strings.Split(page.Markdown, "\n") {
			line = strings.TrimSpace(line)
			if esgLinkedHeading.MatchString(line) || esgServiceAnchor.MatchString(line) {
				continue
			}
			if match := esgHeading.FindStringSubmatch(line); match != nil {
				headings.add(model.ConfidenceMedium, model.MethodText, proof("esg.heading", pageURL(page), line, match[1]))
			}
		}
	}
	return headings
}

func (inv inventory) bCorp() tally {
	bcorp := tally{}
	for _, link := range inv.snapshot.Links {
		if strings.Contains(strings.ToLower(linkURL(link)), "bcorporation.net") {
			bcorp.add(model.ConfidenceMedium, model.MethodLink, linkProof(link, "esg.bcorp_link", "bcorporation.net"))
		}
	}
	for _, page := range inv.pages {
		document(page).Find("img").Each(func(_ int, image *goquery.Selection) {
			caption := image.AttrOr("alt", "") + " " + image.AttrOr("title", "")
			descriptor := caption + " " + image.AttrOr("src", "")
			if bCorpBadge.MatchString(descriptor) && len(strings.Fields(caption)) <= 8 {
				bcorp.add(model.ConfidenceMedium, model.MethodCode, proof("esg.bcorp_badge", pageURL(page), strings.TrimSpace(descriptor), bCorpBadge.FindString(descriptor)))
			}
		})
	}
	return bcorp
}
