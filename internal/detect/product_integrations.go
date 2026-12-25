package detect

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	integrationLogos    = "main img[alt], section img[alt], li img[alt], a img[alt], article img[alt]"
	integrationHeadings = "a h3, a h4, a h5, li h3, li h4, li h5, article h3, article h4, [class*=card] h3, [class*=card] h4, [class*=card] h5, [class*=card] strong"
	pageChrome          = "header, nav, footer"

	minIntegrationCues = 3
	minStoreAppNames   = 10
	minSlugLinks       = 8
)

var (
	integrationTitle = regexp.MustCompile(`(?i)\bintegrations\b|\bintegrated (?:apps|tools|partners|platforms|services)\b|\bintegrates? with\b|\bplug-?ins\b|\b(?:app|apps|integrations?|partner) (?:marketplace|directory|store|gallery|library)\b|\bworks with\b|\bconnects? (?:with|to)\b`)
	chromeToken      = regexp.MustCompile(`^(?:[a-z]+[-_])?(?:footer|nav|menu|social|share|sharing|modal|cookie|breadcrumb)|^header`)
	connectiveWord   = regexp.MustCompile(`\s(?:to|and|for|of|with|your|our|the|on|in|een|und|et|y)\s`)
	integrationCue   = regexp.MustCompile(`(?i)integrat|connect|plug-?in|works? with|zapier|\bsyncs?\b|\bapi\b|compatible|add-?on`)
	genericCards     = words("integrations", "integration", "apps", "all", "featured", "categories", "category", "view all", "learn more", "see all", "browse", "popular", "new", "logo", "partners", "read more", "get started", "contact us", "request a demo", "book a demo", "sign up", "log in", "search", "filter", "menu")
	logoSuffix       = regexp.MustCompile(`(?i)[\s_-]*(logo|icon|logotype|image|img)s?\b`)
	namePrefix       = regexp.MustCompile(`(?i)^(?:(?:learn|read|find out|see|view|discover|explore) more (?:about|on)|connect (?:with|to)|integrate with|integration with)\s+`)
	nameSuffix       = regexp.MustCompile(`(?i)\s+integrations?$`)
	assetName        = regexp.MustCompile(`(?i)_|\bgraphic\b|^\d[\d,.]*\+?\s|\bmore$`)
	listingSegment   = regexp.MustCompile(`^(?:integrat\w*|connect\w*|plugins?|marketplace|app|addons?|extensions?|partners|ecosystem)$`)
	systemIntegrator = regexp.MustCompile(`(?i)\bsystems?[\s_-]+integrat`)
	categoryCards    = map[string]bool{
		"analytics": true, "automation": true, "crm": true, "calendar": true, "storage": true, "mobile": true, "ai": true, "design": true, "compliance": true,
		"collaboration": true, "marketing": true, "guides": true, "playbooks": true, "resources": true, "pricing": true, "documentation": true, "docs": true,
		"support": true, "security": true, "enterprise": true, "developers": true, "blog": true, "webinars": true, "communication": true, "productivity": true,
		"browser extensions": true, "desktop app": true, "android app": true, "ios app": true, "video conferencing": true, "dialers": true, "data sync": true,
		"asset management": true, "content management": true, "customer support": true, "campaigns": true, "engineering blog": true, "events & webinars": true,
		"case studies": true, "free trial": true, "talk to sales": true, "get a demo": true, "download": true, "see more": true, "show more": true, "load more": true,
		"find out more": true, "project management": true, "e-commerce": true, "ecommerce": true, "payments": true, "accounting": true, "hr": true, "sales": true,
	}
)

func (inv inventory) integrationsPage() {
	pages, unknown := inv.typedPages(model.PageIntegrations)
	if unknown {
		inv.findings.Unknown("integration_names", "integrations_page_not_fetched")
		return
	}
	label := companyLabel(inv.domain)
	for _, page := range pages {
		if notFoundPage(page) || ExcludedIntegrationSource(page) || !listingPath(page) || !integrationWording(page) {
			continue
		}
		trigger, ok := integrationHeading(page)
		if !ok {
			continue
		}
		names := integrationNames(page, label)
		if len(names) < 3 || len(names) < minStoreAppNames && mobileAppPage(page) {
			continue
		}
		evidence := proof("integrations.page_names", pageURL(page), trigger+": "+strings.Join(names, ", "), trigger)
		inv.findings.Set(Finding{Attribute: "integration_names", Value: names, Confidence: model.ConfidenceHigh, Method: model.MethodCode, Evidence: []model.Proof{evidence}})
		return
	}
}

func ExcludedIntegrationSource(page model.Page) bool {
	path := strings.ToLower(urlPath(pageURL(page)))
	if strings.Contains(path, "apps") || systemIntegrator.MatchString(path) {
		return true
	}
	doc := document(page)
	return systemIntegrator.MatchString(page.Title + "\n" + doc.Find("title").Text() + "\n" + doc.Find("h1").Text())
}

func listingPath(page model.Page) bool {
	segments := strings.FieldsFunc(urlPath(pageURL(page)), func(r rune) bool { return r == '/' })
	if len(segments) == 0 {
		return true
	}
	tokens := significant(segmentSplit.Split(strings.ToLower(segments[len(segments)-1]), -1))
	return len(tokens) > 0 && listingSegment.MatchString(tokens[len(tokens)-1])
}

func integrationHeading(page model.Page) (string, bool) {
	doc := document(page)
	for _, title := range []string{page.Title, doc.Find("title").First().Text()} {
		if match := integrationTitle.FindString(title); match != "" {
			return match, true
		}
	}
	match := ""
	doc.Find("h1").EachWithBreak(func(_ int, heading *goquery.Selection) bool {
		if !chromeBlock(heading) {
			match = integrationTitle.FindString(heading.Text())
		}
		return match == ""
	})
	return match, match != ""
}

func chromeBlock(selection *goquery.Selection) bool {
	if selection.Closest(pageChrome).Length() > 0 {
		return true
	}
	found := false
	selection.Parents().EachWithBreak(func(_ int, parent *goquery.Selection) bool {
		for _, token := range strings.Fields(strings.ToLower(parent.AttrOr("class", "") + " " + parent.AttrOr("id", ""))) {
			if chromeToken.MatchString(token) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func socialLink(base string, selection *goquery.Selection) bool {
	href := selection.Closest("a").AttrOr("href", "")
	return href != "" && socialHosts[registeredDomain(hostOf(resolveURL(base, href)))]
}

func integrationWording(page model.Page) bool {
	return len(integrationCue.FindAllString(page.Title+"\n"+page.Markdown, minIntegrationCues)) >= minIntegrationCues
}

func mobileAppPage(page model.Page) bool {
	found := false
	document(page).Find("a[href]").EachWithBreak(func(_ int, anchor *goquery.Selection) bool {
		href := anchor.AttrOr("href", "")
		found = anchor.Closest(pageChrome).Length() == 0 && (iosApp.MatchString(href) || androidApp.MatchString(href))
		return !found
	})
	return found
}

func integrationNames(page model.Page, label string) []string {
	names := map[string]string{}
	keep := func(raw string) {
		if name, ok := integrationName(raw, label); ok {
			lower := strings.ToLower(name)
			if _, seen := names[lower]; !seen {
				names[lower] = name
			}
		}
	}
	doc := document(page)
	base := pageURL(page)
	doc.Find(integrationLogos).Each(func(_ int, image *goquery.Selection) {
		if !chromeBlock(image) && !socialLink(base, image) {
			keep(image.AttrOr("alt", ""))
		}
	})
	doc.Find(integrationHeadings).Each(func(_ int, heading *goquery.Selection) {
		if !chromeBlock(heading) && !socialLink(base, heading) {
			keep(heading.Text())
		}
	})
	integrationLinkNames(page, doc, keep)
	list := make([]string, 0, len(names))
	for _, name := range names {
		list = append(list, name)
	}
	sort.Strings(list)
	return list[:min(len(list), 200)]
}

func integrationLinkNames(page model.Page, doc *goquery.Document, keep func(string)) {
	base, err := url.Parse(pageURL(page))
	if err != nil {
		return
	}
	basePath := strings.TrimRight(base.Path, "/")
	if basePath == "" {
		return
	}
	slugs := map[string]bool{}
	doc.Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
		if chromeBlock(anchor) {
			return
		}
		slug := childSlug(base, basePath, anchor.AttrOr("href", ""))
		if slug == "" {
			return
		}
		if name, ok := integrationName(linkLabel(anchor), ""); ok {
			keep(name)
			return
		}
		slugs[slug] = true
	})
	if len(slugs) < minSlugLinks {
		return
	}
	for slug := range slugs {
		keep(slugName(slug))
	}
}

func childSlug(base *url.URL, basePath string, href string) string {
	target, err := base.Parse(href)
	if err != nil || strings.TrimPrefix(target.Hostname(), "www.") != strings.TrimPrefix(base.Hostname(), "www.") {
		return ""
	}
	rest, found := strings.CutPrefix(strings.TrimRight(target.Path, "/"), basePath+"/")
	if !found || rest == "" || strings.Contains(rest, "/") || strings.Contains(rest, ".") {
		return ""
	}
	return rest
}

func linkLabel(anchor *goquery.Selection) string {
	if label := strings.TrimSpace(anchor.AttrOr("aria-label", "")); label != "" {
		return label
	}
	if alt := strings.TrimSpace(anchor.Find("img[alt]").First().AttrOr("alt", "")); alt != "" {
		return alt
	}
	return anchor.Text()
}

func slugName(slug string) string {
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	for i, part := range parts {
		runes := []rune(part)
		parts[i] = strings.ToUpper(string(runes[:1])) + string(runes[1:])
	}
	return strings.Join(parts, " ")
}

func integrationName(raw string, label string) (string, bool) {
	name := strings.Trim(strings.TrimSpace(logoSuffix.ReplaceAllString(spaces.ReplaceAllString(raw, " "), "")), " -_|:·•")
	name = strings.Trim(nameSuffix.ReplaceAllString(namePrefix.ReplaceAllString(name, ""), ""), " -_|:·•.")
	lower := strings.ToLower(name)
	if len(name) < 2 || len(name) > 40 || len(strings.Fields(name)) > 4 || genericCards.MatchString(lower) && len(strings.Fields(lower)) <= 2 || categoryCards[lower] || assetName.MatchString(name) || connectiveWord.MatchString(name) {
		return "", false
	}
	if label != "" && strings.Contains(strings.ReplaceAll(lower, " ", ""), label) {
		return "", false
	}
	return name, true
}
