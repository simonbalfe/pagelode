package detect

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

var (
	apiRule = linkRule{
		name:       "api_docs",
		subdomains: []string{"developer", "developers", "api"},
		paths:      []string{"/docs/api", "/developers", "/developer", "/api-reference", "/api-docs", "/api/docs", "/api/reference", "/api/documentation"},
		anchors:    words("api documentation", "api docs", "api reference", "developer docs", "developer documentation", "developer portal", "documentation technique", "api-dokumentation", "entwickler-dokumentation", "documentación de la api", "documentação da api", "desarrolladores", "développeurs", "entwickler"),
		denyAnchor: words("jobs", "careers", "hiring", "join", "wanted", "offre", "stellen", "empleo", "vacante"),
		urls:       regexp.MustCompile(`\breadme\.io\b|\bdocumenter\.getpostman\.com|\bstoplight\.io\b`),
	}
	apiRenderers = textmatch.MustCompile(`(?i)\bredoc|\bswagger-ui|\bswagger\.json|\bopenapi\.json`)
)

func (inv inventory) apiDocs() {
	result := tally{}
	for _, link := range inv.snapshot.Links {
		inv.apiDocLink(link, &result)
	}
	for _, page := range inv.pages {
		corpus := codeCorpus(page)
		if location := apiRenderers.FindStringIndex(corpus, textmatch.Fold(corpus)); location != nil {
			result.add(model.ConfidenceHigh, model.MethodCode, proof("api_docs.renderer", pageURL(page), snippet(corpus, location[0], location[1]), corpus[location[0]:location[1]]))
		}
	}
	result.set(inv.findings, "has_api_docs")
}

func (inv inventory) apiDocLink(link model.Link, result *tally) {
	if kind := inv.docsKind(link); kind != docsNone {
		if kind != docsAPI {
			return
		}
		confidence := model.ConfidenceMedium
		if subdomainLabel(linkHost(link), inv.domain) == "docs" {
			confidence = model.ConfidenceHigh
		}
		result.add(confidence, model.MethodLink, linkProof(link, "api_docs.docs_link", linkURL(link)))
		return
	}
	if confidence, hit, ok := apiRule.match(link, inv.domain); ok {
		result.add(confidence, model.MethodLink, apiRule.proof(link, hit))
		return
	}
	if ownLink(link, inv.domain) && !contactLink(link) && linkURLPath(link) == "/api" {
		result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "api_docs.path", "/api"))
	}
}
