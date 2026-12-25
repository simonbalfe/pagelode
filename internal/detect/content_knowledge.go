package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	knowledgeRule = linkRule{
		name:       "knowledge_base",
		subdomains: []string{"help", "support", "kb"},
		paths:      []string{"/help", "/knowledge-base", "/kb", "/help-center", "/helpcenter", "/help-centre", "/knowledgebase", "/hilfe", "/aide", "/ayuda", "/ajuda", "/aiuto", "/hjelp", "/hjalp", "/documentation"},
		urls:       regexp.MustCompile(`\bzendesk\.com/hc\b|\bintercom\.help\b|\bfreshdesk\.com/support/solutions|\bhelpscoutdocs\.com|\bdocument360|\bgitbook\.io\b`),
		anchors:    words("help center", "help centre", "knowledge base", "support center", "support centre", "documentation", "hilfe-center", "hilfecenter", "hilfebereich", "wissensdatenbank", "centre d'aide", "base de connaissances", "centro de ayuda", "base de conocimiento", "centro de ajuda", "base de conhecimento", "centro assistenza", "helpcentrum", "kennisbank", "hjälpcenter", "kunskapsbas", "hjelpesenter", "pomoc", "yardım merkezi"),
	}
	ticketForm       = regexp.MustCompile(`/requests/new$|/requests$|/tickets?/new$`)
	helpAnchorLead   = regexp.MustCompile(`^(?:\s*(?:our|the|visit|go to|customer|online|\W))*\s*$`)
	kbLegalPath      = regexp.MustCompile(`privacy|polic|terms|legal|cookie|disclaimer|impressum|accessib|galetes|avis`)
	documentFile     = regexp.MustCompile(`\.(?:pdf|docx?|xlsx?|pptx?|zip|txt|csv|rtf|odt)$`)
	ownKnowledgeBase = regexp.MustCompile(`(?i)\b(?:browse|search|visit|check|read|access|see|explore)\s+(?:through\s+)?(?:our|the)\s+(?:knowledge\s?base|help\s+(?:cent(?:er|re)|docs|articles)|support\s+(?:cent(?:er|re)|articles|docs))\b`)
	apiTerms         = words("api", "apis", "endpoint", "endpoints", "rest", "sdk", "sdks", "authentication")
	helpCenterTerms  = words("help", "help center", "help centre", "help docs", "knowledge base", "support", "support center", "support centre", "faq", "faqs", "user guide", "user guides", "guides", "tutorials", "how-to", "how to")
	selfServeTerms   = words("help center", "help centre", "help docs", "knowledge base", "support center", "support centre", "faq", "faqs", "user guide", "user guides", "guides", "tutorials", "how-to", "how to", "articles")
)

const (
	docsNone = ""
	docsKB   = "kb"
	docsAPI  = "api"
)

func (inv inventory) knowledgeBase() {
	result := tally{}
	for _, link := range inv.snapshot.Links {
		if kind := inv.docsKind(link); kind != docsNone {
			if kind == docsKB {
				result.add(model.ConfidenceMedium, model.MethodLink, linkProof(link, "knowledge_base.help_docs", inv.docsMatched(link)))
			}
			continue
		}
		if confidence, hit, ok := knowledgeRule.match(link, inv.domain); ok && inv.ownHelp(link, hit) {
			result.add(confidence, model.MethodLink, knowledgeRule.proof(link, hit))
			continue
		}
		if inv.supportCenter(link) {
			result.add(model.ConfidenceMedium, model.MethodLink, linkProof(link, "knowledge_base.support_path", "/support"))
		}
	}
	for _, page := range inv.pages {
		if kbLegalPath.MatchString(linkPath(pageURL(page))) {
			continue
		}
		if location := ownKnowledgeBase.FindStringIndex(pageText(page)); location != nil {
			text := pageText(page)
			result.add(model.ConfidenceMedium, model.MethodText, proof("knowledge_base.text", pageURL(page), snippet(text, location[0], location[1]), text[location[0]:location[1]]))
		}
	}
	result.set(inv.findings, "has_knowledge_base")
}

func (inv inventory) ownHelp(link model.Link, hit linkHit) bool {
	if ticketForm.MatchString(linkURLPath(link)) || kbLegalPath.MatchString(linkURLPath(link)) || kbLegalPath.MatchString(linkAnchor(link)) {
		return false
	}
	if hit.kind != "anchor" {
		return true
	}
	if !ownLink(link, inv.domain) {
		return false
	}
	before, _, _ := strings.Cut(linkAnchor(link), hit.matched)
	return helpAnchorLead.MatchString(before)
}

func (inv inventory) supportCenter(link model.Link) bool {
	if !ownLink(link, inv.domain) || contactLink(link) || !pathUnder(linkURLPath(link), "/support") {
		return false
	}
	if selfServeTerms.MatchString(linkAnchor(link)) {
		return true
	}
	if page, ok := inv.linkedPage(link); ok {
		return selfServeTerms.MatchString(normalize(page.Title)) || selfServeTerms.MatchString(pageHeading(page))
	}
	return false
}

func (inv inventory) docsKind(link model.Link) string {
	if !ownLink(link, inv.domain) || pathUnder(linkURLPath(link), "/docs/api") || documentFile.MatchString(linkURLPath(link)) {
		return docsNone
	}
	if subdomainLabel(linkHost(link), inv.domain) == "docs" {
		if inv.helpCenter(link) {
			return docsKB
		}
		return docsAPI
	}
	if pathUnder(linkURLPath(link), "/docs") {
		if inv.mentionsAPI(link) {
			return docsAPI
		}
		return docsKB
	}
	return docsNone
}

func (inv inventory) docsMatched(link model.Link) string {
	if subdomainLabel(linkHost(link), inv.domain) == "docs" {
		return linkHost(link)
	}
	return "/docs"
}

func (inv inventory) mentionsAPI(link model.Link) bool {
	if apiTerms.MatchString(linkAnchor(link)) {
		return true
	}
	if page, ok := inv.linkedPage(link); ok {
		return apiTerms.MatchString(pageText(page))
	}
	return false
}

func (inv inventory) helpCenter(link model.Link) bool {
	if inv.mentionsAPI(link) {
		return false
	}
	if helpCenterTerms.MatchString(linkAnchor(link)) {
		return true
	}
	if page, ok := inv.linkedPage(link); ok {
		return helpCenterTerms.MatchString(normalize(page.Title)) || helpCenterTerms.MatchString(pageHeading(page))
	}
	return false
}
