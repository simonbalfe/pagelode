package detect

import (
	"slices"

	"github.com/simonbalfe/pagelode/internal/model"
)

type inventory struct {
	snapshot model.Snapshot
	findings *Findings
	domain   string
	pages    []model.Page
	byURL    map[string]model.Page
}

func detectLinkInventory(snapshot model.Snapshot, findings *Findings) {
	inv := newInventory(snapshot, findings)
	inv.blog()
	inv.knowledgeBase()
	inv.careers()
	inv.newsletter()
	inv.youtube()
	inv.mobileApp()
	inv.apiDocs()
	inv.integrationsPage()
	inv.caseStudies()
	inv.esg()
	inv.dpa()
	inv.programs()
	inv.academy()
	inv.newsroom()
	inv.comparisonPages()
	inv.personaPages()
}

func newInventory(snapshot model.Snapshot, findings *Findings) inventory {
	domain := companyDomain(snapshot)
	snapshot.Links = slices.DeleteFunc(slices.Clone(snapshot.Links), func(link model.Link) bool {
		return domain != "" && link.SourceURL != "" && registeredDomain(hostOf(link.SourceURL)) != domain && registeredDomain(hostOf(linkURL(link))) != domain
	})
	inv := inventory{snapshot: snapshot, findings: findings, domain: domain, pages: fetchedPages(snapshot), byURL: map[string]model.Page{}}
	for _, page := range inv.pages {
		for _, raw := range pageURLs(page) {
			inv.byURL[urlKey(raw)] = page
		}
	}
	return inv
}

func (inv inventory) linkedPage(link model.Link) (model.Page, bool) {
	page, ok := inv.byURL[urlKey(linkURL(link))]
	return page, ok
}

func (inv inventory) ruleOnly(attribute string, rule linkRule) {
	result := &tally{}
	for _, link := range inv.snapshot.Links {
		confidence, hit, ok := rule.match(link, inv.domain)
		if !ok {
			continue
		}
		if result.add(confidence, model.MethodLink, rule.proof(link, hit)) {
			result.value = linkURL(link)
		}
	}
	result.set(inv.findings, attribute)
}

func (inv inventory) typedPages(pageType string) ([]model.Page, bool) {
	var genuine []model.Page
	attempted, fetchedOK := false, false
	for _, page := range inv.snapshot.PagesOfType(pageType) {
		attempted = true
		if !pageOK(page) {
			continue
		}
		fetchedOK = true
		if inv.genuinePage(page, pageType) {
			genuine = append(genuine, page)
		}
	}
	return genuine, (attempted || inv.selectedForCrawl(pageType)) && !fetchedOK
}

func (inv inventory) selectedForCrawl(pageType string) bool {
	for _, link := range inv.snapshot.Links {
		if link.SelectedForCrawl && slices.Contains(link.MatchedPageTypes, pageType) {
			return true
		}
	}
	return false
}
