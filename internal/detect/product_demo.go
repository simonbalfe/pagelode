package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	demoText     = gated(`\b(book|request|get|schedule|see)\s+(a\s+|an\s+|your\s+|the\s+|my\s+)?((free|live|personali[sz]ed|custom|quick|product|15[\s-]min(ute)?|30[\s-]min(ute)?)\s+)?demo\b|\btalk\s+to\s+(our\s+)?sales\b|\bfree\s+demo\b|\bdemo\s+call\b|\b(agende|agendar|solicite|solicitar|solicita|pedir|pide|reserva|reservar)\s+(uma\s+|una\s+|tu\s+|sua\s+|su\s+)?(demo|demonstração|demostración)\b|\b(demander|réserver|planifier)\s+(une\s+)?démo\b|\bdemo\s+(anfordern|buchen|vereinbaren|aanvragen|plannen|boeken|richiedi|prenota)\b|\b(kostenlose|gratis)\s+demo\b|\b(richiedi|prenota)\s+(una\s+)?demo\b|\blihat\s+demo\b|\bboka\s+(en\s+)?demo\b`)
	demoTaxonomy = map[string]bool{"tag": true, "tags": true, "category": true, "categories": true, "blog": true}
	demoSlugs    = map[string]bool{"demo": true, "request-demo": true, "book-demo": true, "request-a-demo": true, "book-a-demo": true, "get-a-demo": true, "get-demo": true, "schedule-demo": true, "schedule-a-demo": true, "demo-request": true, "see-a-demo": true}
)

func detectDemo(snapshot model.Snapshot, findings *Findings) {
	for _, page := range contentPages(snapshot) {
		demoPage(page, findings)
	}
	domain := companyDomain(snapshot)
	for _, link := range snapshot.Links {
		demoLink(link, domain, findings)
	}
}

func demoPage(page model.Page, findings *Findings) {
	url := pageURL(page)
	if hit, ok := findFolded(pageText(page), foldedPageText(page), demoText); ok {
		setTrue(findings, "offers_demo", model.ConfidenceMedium, model.MethodText, hitProof("demo.cta_text", url, hit))
	}
	for _, item := range assets(page) {
		if item.Kind == "class" || item.Kind == "inline" {
			continue
		}
		if schedulerDemo(item.Value) {
			setTrue(findings, "offers_demo", model.ConfidenceHigh, item.method(), proof("demo.scheduler_asset", url, item.Value, item.Value))
		}
	}
}

func demoLink(link model.Link, domain string, findings *Findings) {
	target := linkURL(link)
	switch {
	case link.IsInternal && demoSlug(target):
		setTrue(findings, "offers_demo", model.ConfidenceHigh, model.MethodLink, linkProof(link, "demo.slug_link", target))
	case schedulerDemo(strings.ToLower(target)):
		setTrue(findings, "offers_demo", model.ConfidenceHigh, model.MethodLink, linkProof(link, "demo.scheduler_link", target))
	case ownLink(link, domain) && demoText.MatchString(linkAnchor(link)):
		setTrue(findings, "offers_demo", model.ConfidenceMedium, model.MethodLink, linkProof(link, "demo.cta_anchor", demoText.FindString(linkAnchor(link))))
	}
}

func demoSlug(target string) bool {
	segments := pathSegments(target)
	if len(segments) > 0 && demoTaxonomy[segments[0]] {
		return false
	}
	for _, segment := range segments[:min(2, len(segments))] {
		if demoSlugs[segment] {
			return true
		}
	}
	return false
}

func schedulerDemo(value string) bool {
	return (containsBounded(value, "calendly.com/") || containsBounded(value, "chilipiper.com")) && strings.Contains(value, "demo")
}
