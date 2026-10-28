package sitemap

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/pkg/fetch"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

const (
	PageAbout        = "about"
	PageTeam         = "team"
	PageProducts     = "products_services"
	PageContact      = "contact"
	PageOffices      = "offices_locations"
	PagePricing      = "pricing"
	PageCaseStudies  = "case_studies"
	PagePartners     = "partners"
	PageIntegrations = "integrations"
	PageIndustries   = "industries"
	PageTrust        = "trust_security_legal"
	PageCareers      = "careers"
	PageBlog         = "blog"
	PageDocs         = "docs_help"
)

var PageTypes = []string{PageAbout, PageTeam, PageProducts, PageContact, PageOffices, PagePricing, PageCaseStudies, PagePartners, PageIntegrations, PageIndustries, PageTrust, PageCareers, PageBlog, PageDocs}

const (
	regionHeader  = "header"
	regionNav     = "nav"
	regionFooter  = "footer"
	regionBody    = "body"
	regionSitemap = "sitemap"
)

const (
	maximumProductPages = 5
	maximumOfficePages  = 3
)

type Page struct {
	Type   string `json:"type"`
	URL    string `json:"url"`
	Anchor string `json:"anchor,omitempty"`
	Region string `json:"region,omitempty"`
	Score  int    `json:"score"`
	Source string `json:"source"`
}

var pageKeywords = map[string][]string{
	PageAbout:        {"about", "about us", "mission", "story", "our story", "history", "who we are", "whoweare", "company", "our company"},
	PageTeam:         {"team", "our team", "leadership", "management", "leaders", "executive", "executives", "officers", "governance", "board", "personnel", "founder", "founders", "providers", "people", "our people"},
	PageProducts:     {"products", "product", "services", "service", "solutions", "solution", "platform", "features", "what we do", "offerings"},
	PageContact:      {"contact", "contact us", "get in touch", "reach us", "talk to us"},
	PageOffices:      {"office", "offices", "location", "locations", "find a store", "store locator", "stores", "branches"},
	PagePricing:      {"pricing", "plans", "plans and pricing", "subscriptions", "prices", "rates"},
	PageCaseStudies:  {"case studies", "case study", "customers", "clients", "customer stories", "success stories", "our work"},
	PagePartners:     {"partner", "partners", "partner program", "affiliate", "affiliates", "reseller", "resellers"},
	PageIntegrations: {"integrations", "integration", "technology partners", "apps", "connectors", "marketplace"},
	PageIndustries:   {"industry", "industries", "sectors", "verticals", "who we serve"},
	PageTrust:        {"security", "trust", "compliance", "legal", "privacy", "dpa"},
	PageCareers:      {"careers", "career", "jobs", "job openings", "join us", "work with us", "hiring", "vacancies", "open positions", "open roles"},
	PageBlog:         {"blog", "blogs", "news", "insights", "articles"},
	PageDocs:         {"docs", "documentation", "help", "help center", "help centre", "knowledge base", "faq", "faqs", "support center"},
}

var (
	tokenSplit     = regexp.MustCompile(`[/\-_.]+`)
	anchorPatterns = map[string]*regexp.Regexp{}
	customerAccess = regexp.MustCompile(`(?i)\b(login|log in|sign in|signin|portal|support)\b`)
	salesAnchor    = regexp.MustCompile(`(?i)\bsales\b`)
	nonWord        = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	accountLink    = regexp.MustCompile(`(?i)\b(login|log in|signin|sign in|signup|sign up|register|get started|start free|free trial|trial|demo|book a demo|account|dashboard)\b`)
	fillers        = map[string]bool{"us": true, "our": true, "the": true, "page": true, "and": true, "&": true, "en": true}
	contentRoots   = map[string]bool{"blog": true, "blogs": true, "news": true, "insights": true, "articles": true, "article": true, "resources": true, "press": true, "posts": true, "post": true, "category": true, "categories": true, "tag": true, "tags": true, "events": true, "changelog": true, "docs": true, "webinars": true, "webinar": true, "podcast": true, "podcasts": true, "videos": true, "guides": true, "ebooks": true, "whitepapers": true}
	productRoots   = map[string]bool{"products": true, "product": true, "solutions": true, "solution": true, "platform": true, "features": true}
	trustTiers     = map[string]int{"security": 3, "trust": 3, "compliance": 3, "dpa": 2, "legal": 1}
)

func init() {
	for _, keywords := range pageKeywords {
		for _, keyword := range keywords {
			anchorPatterns[keyword] = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(keyword) + `\b`)
		}
	}
}

type link struct {
	url      string
	anchor   string
	region   string
	group    string
	internal bool
	types    []string
}

func ClassifyPages(document, pageURL string, sitemapURLs []string) []Page {
	return classifyPages(document, pageURL, sitemapURLs, nil)
}

func classifyPages(document, pageURL string, sitemapURLs []string, dead map[string]bool) []Page {
	site := registeredDomain(hostOf(pageURL))
	all := extractLinks(document, pageURL, site)
	for _, raw := range sitemapURLs {
		normalized, ok := normalizeLink(raw, "")
		if !ok {
			continue
		}
		all = append(all, link{url: normalized, region: regionSitemap, internal: site != "" && registeredDomain(hostOf(normalized)) == site})
	}
	all = dedupLinks(all, dead)
	matchLinks(all)
	return selectPages(all, pageURL)
}

func (s *Service) readStart(ctx context.Context, current *run) error {
	document, err := s.load(ctx, current.request.URL)
	if errors.Is(err, fetch.ErrSaturated) {
		return err
	}
	if err != nil || document.StatusCode >= 400 || document.Type != fetch.ContentHTML {
		return nil
	}
	current.startHTML = document.HTML
	if document.FinalURL != "" {
		current.startURL = document.FinalURL
	}
	return nil
}

func (r *run) markDead(target string, document fetch.Document) {
	if fetch.Classify(document).Kind != fetch.Dead {
		return
	}
	for _, raw := range []string{target, document.FinalURL} {
		if normalized, ok := normalizeLink(raw, ""); ok {
			r.dead[normalized] = true
		}
	}
}

func (r *run) classify() []Page {
	var fallback []string
	for _, entry := range r.report.URLs {
		if entry.Source == sourceSitemap {
			fallback = append(fallback, entry.URL)
		}
	}
	return classifyPages(r.startHTML, r.startURL, fallback, r.dead)
}

func extractLinks(document, pageURL, site string) []link {
	if strings.TrimSpace(document) == "" {
		return nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(document))
	if err != nil {
		return nil
	}
	base := pageURL
	if href, ok := doc.Find("base[href]").First().Attr("href"); ok {
		if resolved, err := resolveLink(strings.TrimSpace(href), pageURL); err == nil {
			base = resolved
		}
	}
	groups := map[*html.Node]string{}
	var out []link
	doc.Find("a[href], area[href]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		raw, _ := s.Attr("href")
		raw = strings.TrimSpace(raw)
		if raw == "" || raw == "#" || strings.HasPrefix(strings.ToLower(raw), "javascript:") {
			return true
		}
		normalized, ok := normalizeLink(raw, base)
		if !ok {
			return true
		}
		out = append(out, link{
			url:      normalized,
			anchor:   anchorText(s),
			region:   linkRegion(s),
			group:    menuGroup(s, groups),
			internal: site != "" && registeredDomain(hostOf(normalized)) == site,
		})
		return len(out) < maximumPageLinks
	})
	return out
}

func hostOf(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func anchorText(s *goquery.Selection) string {
	if text := collapseSpace(s.Text()); text != "" {
		return text
	}
	for _, attr := range []string{"aria-label", "title"} {
		if v, ok := s.Attr(attr); ok && collapseSpace(v) != "" {
			return collapseSpace(v)
		}
	}
	if v, ok := s.Attr("alt"); ok && goquery.NodeName(s) == "area" && collapseSpace(v) != "" {
		return collapseSpace(v)
	}
	alt := ""
	s.Find("img[alt]").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		v, _ := img.Attr("alt")
		alt = collapseSpace(v)
		return alt == ""
	})
	return alt
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func linkRegion(s *goquery.Selection) string {
	for node := s.Get(0).Parent; node != nil; node = node.Parent {
		if node.Type != html.ElementNode {
			continue
		}
		role := ""
		for _, attr := range node.Attr {
			if attr.Key == "role" {
				role = strings.ToLower(strings.TrimSpace(attr.Val))
			}
		}
		switch {
		case node.Data == "header" || role == "banner":
			return regionHeader
		case node.Data == "nav" || role == "navigation":
			return regionNav
		case node.Data == "footer" || role == "contentinfo":
			return regionFooter
		}
	}
	return regionBody
}

func menuGroup(s *goquery.Selection, groups map[*html.Node]string) string {
	for node := s.Get(0).Parent; node != nil; node = node.Parent {
		if node.Type != html.ElementNode {
			continue
		}
		if node.Data == "li" {
			if sub := submenu(node); sub != nil {
				return groupID(sub, groups)
			}
		}
		if menuList(node) {
			return groupID(node, groups)
		}
	}
	return ""
}

func menuList(node *html.Node) bool {
	return node.Data == "ul" || node.Data == "ol" || node.Data == "nav" || node.Data == "menu"
}

func submenu(node *html.Node) *html.Node {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if menuList(child) {
			return child
		}
		if found := submenu(child); found != nil {
			return found
		}
	}
	return nil
}

func groupID(node *html.Node, groups map[*html.Node]string) string {
	if id, ok := groups[node]; ok {
		return id
	}
	prefix := "g"
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && parent.Data == "li" {
			prefix = "s"
			break
		}
	}
	id := fmt.Sprintf("%s%d", prefix, len(groups)+1)
	groups[node] = id
	return id
}

func resolveLink(raw, base string) (string, error) {
	ref, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if base != "" {
		baseURL, err := url.Parse(base)
		if err != nil {
			return "", err
		}
		ref = baseURL.ResolveReference(ref)
	}
	return ref.String(), nil
}

func normalizeLink(raw, base string) (string, bool) {
	resolved, err := resolveLink(strings.TrimSpace(raw), base)
	if err != nil {
		return "", false
	}
	ref, err := url.Parse(resolved)
	if err != nil {
		return "", false
	}
	ref.Scheme = strings.ToLower(ref.Scheme)
	if (ref.Scheme != "http" && ref.Scheme != "https") || ref.Host == "" {
		return "", false
	}
	ref.Host = strings.ToLower(ref.Host)
	ref.Fragment = ""
	ref.RawFragment = ""
	ref.User = nil
	if ref.RawQuery != "" {
		query := ref.Query()
		for key := range query {
			k := strings.ToLower(key)
			if strings.HasPrefix(k, "utm_") || k == "gclid" || k == "fbclid" {
				query.Del(key)
			}
		}
		ref.RawQuery = query.Encode()
	}
	ref.ForceQuery = false
	ref.Path = strings.TrimRight(ref.Path, "/")
	ref.RawPath = ""
	return ref.String(), true
}

func registeredDomain(host string) string {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	host = strings.TrimPrefix(host, "www.")
	if host == "" {
		return ""
	}
	if domain, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return domain
	}
	return host
}

func dedupLinks(all []link, dead map[string]bool) []link {
	type key struct{ url, anchor, region string }
	seen := map[key]bool{}
	out := all[:0]
	for _, l := range all {
		k := key{l.url, l.anchor, l.region}
		if seen[k] || dead[l.url] {
			continue
		}
		seen[k] = true
		out = append(out, l)
	}
	return out
}

func pathTokens(raw string) [][]string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	segments := segmentsOf(parsed.Path)
	if len(segments) > 2 {
		segments = segments[:2]
	}
	var out [][]string
	for _, segment := range segments {
		var tokens []string
		for _, token := range tokenSplit.Split(strings.ToLower(segment), -1) {
			if token != "" {
				tokens = append(tokens, token)
			}
		}
		out = append(out, tokens)
	}
	return out
}

func segmentsOf(path string) []string {
	var out []string
	for _, segment := range strings.Split(path, "/") {
		if segment != "" {
			out = append(out, segment)
		}
	}
	return out
}

func tokensMatch(segments [][]string, keyword string) bool {
	want := strings.Fields(keyword)
	for s, tokens := range segments {
		strict := s == 1 && contentSection(segments[0])
		for i := 0; i+len(want) <= len(tokens); i++ {
			if covers(tokens, want, i, strict) {
				return true
			}
		}
	}
	return false
}

func contentSection(tokens []string) bool {
	for _, token := range tokens {
		if contentRoots[token] {
			return true
		}
	}
	return false
}

func covers(tokens, want []string, at int, strict bool) bool {
	for j, w := range want {
		if tokens[at+j] != w {
			return false
		}
	}
	if !strict {
		return true
	}
	for j, token := range tokens {
		if (j < at || j >= at+len(want)) && !fillers[token] {
			return false
		}
	}
	return true
}

type typeMatch struct {
	url, anchor bool
	keywords    []string
}

func matchLink(l link) map[string]*typeMatch {
	tokens := pathTokens(l.url)
	anchor := strings.ToLower(l.anchor)
	anchorOK := anchor != "" && len(strings.Fields(anchor)) <= 6 && l.region != regionSitemap
	out := map[string]*typeMatch{}
	for pageType, keywords := range pageKeywords {
		m := &typeMatch{}
		for _, keyword := range keywords {
			hit := false
			if tokensMatch(tokens, keyword) {
				m.url, hit = true, true
			}
			if anchorOK && anchorPatterns[keyword].MatchString(anchor) {
				m.anchor, hit = true, true
			}
			if hit {
				m.keywords = append(m.keywords, keyword)
			}
		}
		if m.url || m.anchor {
			out[pageType] = m
		}
	}
	return out
}

func onlyKeywords(m *typeMatch, allowed ...string) bool {
	for _, k := range m.keywords {
		found := false
		for _, a := range allowed {
			if k == a {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func matchLinks(all []link) {
	matches := make([]map[string]*typeMatch, len(all))
	productGroups := map[string]bool{}
	for i, l := range all {
		all[i].types = nil
		if !l.internal {
			continue
		}
		matches[i] = matchLink(l)
		if _, ok := matches[i][PageProducts]; ok && l.group != "" {
			productGroups[l.group] = true
		}
	}
	for i, l := range all {
		m := matches[i]
		if m == nil {
			continue
		}
		anchorLower := strings.ToLower(l.anchor)
		var tokens []string
		for _, segment := range pathTokens(l.url) {
			tokens = append(tokens, segment...)
		}
		if about, ok := m[PageAbout]; ok && onlyKeywords(about, "company") && l.region != regionHeader && l.region != regionNav && l.region != regionFooter {
			delete(m, PageAbout)
		}
		if team, ok := m[PageTeam]; ok && l.group != "" && productGroups[l.group] && onlyKeywords(team, "team", "people", "our team", "our people") && extraWords(anchorLower, team.keywords) {
			delete(m, PageTeam)
		}
		if _, ok := m[PageCaseStudies]; ok && (customerAccess.MatchString(anchorLower) || customerAccess.MatchString(strings.Join(tokens, " "))) {
			delete(m, PageCaseStudies)
		}
		if integ, ok := m[PageIntegrations]; ok {
			for _, k := range integ.keywords {
				if k == "technology partners" {
					delete(m, PagePartners)
				}
			}
			if onlyKeywords(integ, "apps") && !integ.anchor && l.region != regionNav {
				delete(m, PageIntegrations)
			}
		}
		if pricing, ok := m[PagePricing]; ok && !pricing.url && strings.TrimSpace(anchorLower) == "subscribe" {
			delete(m, PagePricing)
		}
		for _, pageType := range PageTypes {
			if _, ok := m[pageType]; ok {
				all[i].types = append(all[i].types, pageType)
			}
		}
	}
}

func extraWords(anchor string, keywords []string) bool {
	rest := anchor
	for _, k := range keywords {
		rest = anchorPatterns[k].ReplaceAllString(rest, " ")
	}
	return strings.TrimSpace(nonWord.ReplaceAllString(rest, " ")) != ""
}

type candidate struct {
	index int
	url   string
	score int
	sales bool
}

func score(l link, pageType, finalHost string) int {
	tm := matchLink(l)[pageType]
	total := 0
	if tm != nil && tm.url {
		total += 3
	}
	if tm != nil && tm.anchor {
		total += 3
	}
	if tm != nil && pageType == PageTrust {
		tier := 0
		for _, k := range tm.keywords {
			tier = max(tier, trustTiers[k])
		}
		total += tier
	}
	switch l.region {
	case regionHeader, regionNav:
		total += 2
	case regionFooter:
		total++
	}
	parsed, err := url.Parse(l.url)
	if err != nil {
		return total
	}
	switch len(segmentsOf(parsed.Path)) {
	case 1:
		total += 2
	case 2:
		total++
	}
	if finalHost != "" && strings.EqualFold(parsed.Hostname(), finalHost) {
		total++
	}
	return total
}

func ranked(all []link, indexes []int, pageType, finalHost string) []candidate {
	best := map[string]candidate{}
	var order []string
	for _, i := range indexes {
		l := all[i]
		c := candidate{index: i, url: l.url, score: score(l, pageType, finalHost), sales: salesAnchor.MatchString(l.anchor)}
		prev, ok := best[c.url]
		if !ok {
			order = append(order, c.url)
		}
		if !ok || c.score > prev.score || (c.score == prev.score && prev.sales && !c.sales) {
			best[c.url] = c
		}
	}
	out := make([]candidate, 0, len(order))
	for _, u := range order {
		out = append(out, best[u])
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].score != out[b].score {
			return out[a].score > out[b].score
		}
		if pageType == PageContact && out[a].sales != out[b].sales {
			return !out[a].sales
		}
		return len(out[a].url) < len(out[b].url)
	})
	return out
}

func hasType(l link, pageType string) bool {
	for _, t := range l.types {
		if t == pageType {
			return true
		}
	}
	return false
}

func selectPages(all []link, finalURL string) []Page {
	finalHost := hostOf(finalURL)
	pages := []Page{}
	for _, pageType := range PageTypes {
		var direct, fallback []int
		for i, l := range all {
			if !hasType(l, pageType) {
				continue
			}
			if l.region == regionSitemap {
				fallback = append(fallback, i)
			} else {
				direct = append(direct, i)
			}
		}
		if pageType == PageIndustries && len(direct) == 0 && len(fallback) == 0 {
			direct, fallback = solutionChildren(all)
		}
		pool := direct
		if len(pool) == 0 {
			pool = fallback
		}
		if len(pool) == 0 {
			continue
		}
		cands := ranked(all, pool, pageType, finalHost)
		var picks []candidate
		switch pageType {
		case PageProducts:
			picks = productPicks(all, cands, finalHost)
		case PageOffices:
			picks = cands[:min(maximumOfficePages, len(cands))]
		default:
			picks = cands[:1]
		}
		for _, c := range picks {
			l := all[c.index]
			page := Page{Type: pageType, URL: c.url, Anchor: l.anchor, Region: l.region, Score: c.score, Source: sourceLink}
			if l.region == regionSitemap {
				page.Region, page.Source = "", sourceSitemap
			}
			pages = append(pages, page)
		}
	}
	return pages
}

func solutionChildren(all []link) (direct, fallback []int) {
	for i, l := range all {
		if !l.internal {
			continue
		}
		parsed, err := url.Parse(l.url)
		if err != nil {
			continue
		}
		segments := segmentsOf(strings.ToLower(parsed.Path))
		if len(segments) != 2 || (segments[0] != "solutions" && segments[0] != "solution") {
			continue
		}
		if !hasType(l, PageIndustries) {
			all[i].types = append(all[i].types, PageIndustries)
		}
		if l.region == regionSitemap {
			fallback = append(fallback, i)
		} else {
			direct = append(direct, i)
		}
	}
	return direct, fallback
}

func productPicks(all []link, cands []candidate, finalHost string) []candidate {
	index := cands[0]
	for _, c := range cands {
		if parsed, err := url.Parse(c.url); err == nil && len(segmentsOf(parsed.Path)) == 1 {
			index = c
			break
		}
	}
	picks := []candidate{index}
	picked := map[string]bool{index.url: true}
	indexPath := ""
	if parsed, err := url.Parse(index.url); err == nil {
		indexPath = strings.TrimRight(parsed.Path, "/") + "/"
	}
	for _, c := range cands {
		if len(picks) == maximumProductPages {
			break
		}
		if picked[c.url] {
			continue
		}
		if sameMenu(all[index.index], all[c.index]) || productChild(c.url, indexPath) {
			picks = append(picks, c)
			picked[c.url] = true
		}
	}
	if !productMenu(all, all[index.index]) {
		return picks
	}
	for i, l := range all {
		if len(picks) == maximumProductPages {
			break
		}
		if picked[l.url] || !sameMenu(all[index.index], l) || !menuProduct(l) {
			continue
		}
		picks = append(picks, candidate{index: i, url: l.url, score: score(l, PageProducts, finalHost)})
		picked[l.url] = true
	}
	return picks
}

func sameMenu(a, b link) bool {
	return a.group != "" && a.group == b.group
}

func productChild(raw, indexPath string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if indexPath != "/" && strings.HasPrefix(parsed.Path, indexPath) {
		return true
	}
	segments := segmentsOf(strings.ToLower(parsed.Path))
	return len(segments) >= 2 && productRoots[segments[0]]
}

func productMenu(all []link, index link) bool {
	if index.group == "" || (index.region != regionHeader && index.region != regionNav) {
		return false
	}
	if strings.HasPrefix(index.group, "s") {
		return true
	}
	for _, l := range all {
		if !sameMenu(index, l) {
			continue
		}
		for _, t := range l.types {
			if t != PageProducts {
				return false
			}
		}
	}
	return true
}

func menuProduct(l link) bool {
	if !l.internal || len(l.types) > 0 || accountLink.MatchString(l.anchor) {
		return false
	}
	parsed, err := url.Parse(l.url)
	if err != nil {
		return false
	}
	segments := segmentsOf(strings.ToLower(parsed.Path))
	if len(segments) == 0 || contentRoots[segments[0]] {
		return false
	}
	var tokens []string
	for _, segment := range pathTokens(l.url) {
		tokens = append(tokens, segment...)
	}
	return !accountLink.MatchString(strings.Join(tokens, " "))
}
