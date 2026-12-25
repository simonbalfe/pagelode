package audit

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	sectionPage      = "page"
	sectionDeep      = "deep"
	sectionLinks     = "links"
	sectionStructure = "structure"
	sectionCode      = "code"
	sectionDates     = "dates"
	sectionDNS       = "dns"
	sectionState     = "state"

	pageBudget      = 70000
	structureBudget = 8000
	linkBudget      = 10000
	codeBudget      = 14000
	maxLinks        = 220
	maxPerList      = 40
	maxInlineScript = 240
	markerWindow    = 120
	markerContext   = 40
	maxDates        = 5
	maxSitemapDates = 20

	minQuoteFragment = 12
)

var (
	markdownImage  = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	markdownLink   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	blankLines     = regexp.MustCompile(`\n{3,}`)
	comparisonLink = regexp.MustCompile(`alternativ|/compar|-vs-|/vs(/|$)|versus`)
	jsonLDDate     = regexp.MustCompile(`"(?:dateModified|datePublished)"\s*:\s*"([^"]+)"`)
	codeMarkers    = []string{"fbq(", "gtag(", "aw-", "_linkedin_partner_id", "twq(", "ttq.", "shopify.", "woocommerce", "intercom", "tawk", "crisp", "zendesk", "greenhouse", "lever.co", "workable", "ashbyhq", "bamboohr", "myworkdayjobs", "smartrecruiters", "recruitee", "breezy.hr", "applytojob", "icims"}
)

type section struct {
	kind string
	url  string
	text string
}

type Bundle struct {
	sections []section
}

func (b Bundle) render() string {
	var content strings.Builder
	for _, entry := range b.sections {
		fmt.Fprintf(&content, "## %s %s\n%s\n\n", entry.kind, entry.url, entry.text)
	}
	return content.String()
}

func (b Bundle) locate(quote string) []string {
	fragments := quoteFragments(quote)
	var found []string
	for _, entry := range b.sections {
		haystack := quoteText(entry.text)
		for _, fragment := range fragments {
			if strings.Contains(haystack, fragment) && !slices.Contains(found, entry.kind) {
				found = append(found, entry.kind)
			}
		}
	}
	return found
}

func quoteFragments(quote string) []string {
	whole := quoteText(quote)
	fragments := []string{}
	if whole != "" {
		fragments = append(fragments, whole)
	}
	parts := strings.Split(strings.ReplaceAll(whole, "\u2026", "..."), "...")
	if len(parts) < 2 {
		return fragments
	}
	for _, part := range parts {
		if part = strings.TrimSpace(part); len(part) >= minQuoteFragment {
			fragments = append(fragments, part)
		}
	}
	return fragments
}

func quoteText(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(typography.Replace(text))), " ")
}

var typography = strings.NewReplacer("\u00a0", " ", "\u2010", "-", "\u2011", "-", "\u2012", "-", "\u2013", "-", "\u2014", "-", "\u2019", "'", "\u2018", "'", "\u201c", `"`, "\u201d", `"`, "*", "", "#", "", "\\", "")

func buildBundle(route string, snapshot model.Snapshot, fresh Fresh) Bundle {
	switch route {
	case RoutePage:
		return pageBundle(snapshot, fresh)
	case RouteCode:
		return codeBundle(snapshot)
	case RouteDNS:
		return dnsBundle(fresh)
	}
	return stateBundle(fresh)
}

func pageBundle(snapshot model.Snapshot, fresh Fresh) Bundle {
	var bundle Bundle
	bundle.sections = append(bundle.sections, pageSections(snapshot)...)
	bundle.sections = append(bundle.sections, section{kind: sectionLinks, text: linkList(snapshot)})
	bundle.sections = append(bundle.sections, structureSections(snapshot)...)
	for _, page := range fresh.Deep {
		bundle.sections = append(bundle.sections, section{kind: sectionDeep, url: page.URL, text: page.Text})
	}
	return bundle
}

func codeBundle(snapshot model.Snapshot) Bundle {
	var bundle Bundle
	bundle.sections = append(bundle.sections, structureSections(snapshot)...)
	bundle.sections = append(bundle.sections, codeSections(snapshot)...)
	bundle.sections = append(bundle.sections, section{kind: sectionLinks, text: linkList(snapshot)})
	bundle.sections = append(bundle.sections, section{kind: sectionDates, text: dateList(snapshot)})
	return bundle
}

func dnsBundle(fresh Fresh) Bundle {
	if fresh.DNS == nil {
		return Bundle{}
	}
	var text strings.Builder
	fmt.Fprintf(&text, "domain: %s\n", fresh.DNS.Domain)
	for _, group := range []struct {
		label  string
		values []string
	}{{"MX", fresh.DNS.MX}, {"TXT", fresh.DNS.TXT}, {"_dmarc TXT", fresh.DNS.DMARC}, {"NS", fresh.DNS.NS}} {
		fmt.Fprintf(&text, "%s records:\n", group.label)
		for _, value := range group.values {
			fmt.Fprintf(&text, "- %s\n", value)
		}
		if len(group.values) == 0 {
			text.WriteString("- (none)\n")
		}
	}
	registration := fresh.DNS.Registration
	if registration == "" {
		registration = "(none)"
	}
	fmt.Fprintf(&text, "Registration: %s\n", registration)
	text.WriteString("Ad library:\n")
	for _, line := range fresh.DNS.AdLibrary {
		text.WriteString(line + "\n")
	}
	if len(fresh.DNS.AdLibrary) == 0 {
		text.WriteString("(not checked)\n")
	}
	return Bundle{sections: []section{{kind: sectionDNS, text: text.String()}}}
}

func stateBundle(fresh Fresh) Bundle {
	if fresh.State == nil {
		return Bundle{}
	}
	state := fresh.State
	text := fmt.Sprintf("requested: %s\nstatus: %d\nfinal url: %s\ntitle: %s\nerror: %s\nname servers: %s\ncontent:\n%s", state.Requested, state.Status, state.FinalURL, state.Title, state.Error, strings.Join(state.NameServers, ", "), state.Text)
	return Bundle{sections: []section{{kind: sectionState, text: text}}}
}

func pageSections(snapshot model.Snapshot) []section {
	var usable []model.Page
	seen := map[string]bool{}
	for _, page := range snapshot.Pages {
		url := pageAddress(page)
		if page.Error != "" || strings.TrimSpace(page.Markdown) == "" || seen[url] {
			continue
		}
		seen[url] = true
		usable = append(usable, page)
	}
	total := 0
	cleaned := make([]string, len(usable))
	for index, page := range usable {
		cleaned[index] = cleanMarkdown(page.Markdown)
		total += len(cleaned[index])
	}
	sections := make([]section, 0, len(usable))
	for index, page := range usable {
		text := cleaned[index]
		if total > pageBudget {
			text = truncate(text, len(text)*pageBudget/total)
		}
		sections = append(sections, section{kind: sectionPage, url: pageAddress(page) + " (" + page.PageType + ")", text: text})
	}
	return sections
}

func pageAddress(page model.Page) string {
	if page.FinalURL != "" {
		return page.FinalURL
	}
	return page.RequestedURL
}

func cleanMarkdown(markdown string) string {
	text := markdownImage.ReplaceAllString(markdown, "")
	text = markdownLink.ReplaceAllString(text, "$1")
	return strings.TrimSpace(blankLines.ReplaceAllString(text, "\n\n"))
}

func truncate(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "")
}

func linkList(snapshot model.Snapshot) string {
	links := slices.Clone(snapshot.Links)
	slices.SortStableFunc(links, func(a, b model.Link) int { return linkRank(a) - linkRank(b) })
	var text strings.Builder
	seen := map[string]bool{}
	count := 0
	for _, link := range links {
		if seen[link.URLNormalized] || link.URLNormalized == "" {
			continue
		}
		seen[link.URLNormalized] = true
		fmt.Fprintf(&text, "- %s -> %s [%s]\n", collapse(link.AnchorText), link.URLNormalized, link.Region)
		count++
		if count == maxLinks || text.Len() > linkBudget {
			break
		}
	}
	return text.String()
}

func linkRank(link model.Link) int {
	if comparisonLink.MatchString(strings.ToLower(link.URLNormalized)) {
		return -1
	}
	switch link.Region {
	case model.RegionHeader, model.RegionNav:
		return 0
	case model.RegionFooter:
		return 1
	case model.RegionBody:
		return 2
	}
	return 3
}

func collapse(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func structureSections(snapshot model.Snapshot) []section {
	var sections []section
	remaining := structureBudget
	for _, page := range snapshot.Pages {
		if page.HTML == "" || remaining <= 0 {
			continue
		}
		text := truncate(pageStructure(page), remaining)
		remaining -= len(text)
		sections = append(sections, section{kind: sectionStructure, url: pageAddress(page), text: text})
	}
	return sections
}

func pageStructure(page model.Page) string {
	document, err := goquery.NewDocumentFromReader(strings.NewReader(page.HTML))
	if err != nil {
		return ""
	}
	var text strings.Builder
	fmt.Fprintf(&text, "title: %s\n", collapse(page.Title))
	fmt.Fprintf(&text, "html lang: %s\n", document.Find("html").AttrOr("lang", ""))
	fmt.Fprintf(&text, "viewport meta: %t\n", document.Find(`meta[name="viewport"]`).Length() > 0)
	fmt.Fprintf(&text, "generator: %s\n", document.Find(`meta[name="generator"]`).AttrOr("content", ""))
	fmt.Fprintf(&text, "body class: %s\n", truncate(document.Find("body").AttrOr("class", ""), 300))
	writeList(&text, "hreflang", attributes(document, "link[hreflang]", "hreflang"))
	writeList(&text, "image alts", attributes(document, "img[alt]", "alt"))
	writeList(&text, "iframes", attributes(document, "iframe[src]", "src"))
	writeList(&text, "forms", formSummaries(document))
	return text.String()
}

func attributes(document *goquery.Document, selector string, name string) []string {
	var values []string
	document.Find(selector).Each(func(_ int, node *goquery.Selection) {
		value := collapse(node.AttrOr(name, ""))
		if value != "" && !slices.Contains(values, value) && len(values) < maxPerList {
			values = append(values, truncate(value, 160))
		}
	})
	return values
}

func formSummaries(document *goquery.Document) []string {
	var forms []string
	document.Find("form").Each(func(_ int, form *goquery.Selection) {
		var fields []string
		form.Find("input, textarea, select, button").Each(func(_ int, field *goquery.Selection) {
			label := field.AttrOr("type", goquery.NodeName(field))
			if name := field.AttrOr("name", field.AttrOr("placeholder", "")); name != "" {
				label += ":" + name
			}
			if goquery.NodeName(field) == "button" {
				label += ":" + collapse(field.Text())
			}
			fields = append(fields, truncate(label, 60))
		})
		if len(forms) < maxPerList {
			forms = append(forms, truncate("action="+form.AttrOr("action", "")+" fields="+strings.Join(fields, ", "), 400))
		}
	})
	return forms
}

func writeList(text *strings.Builder, label string, values []string) {
	if len(values) == 0 {
		return
	}
	fmt.Fprintf(text, "%s:\n", label)
	for _, value := range values {
		fmt.Fprintf(text, "- %s\n", value)
	}
}

func codeSections(snapshot model.Snapshot) []section {
	texts := make([]string, len(snapshot.Pages))
	for i, page := range snapshot.Pages {
		texts[i] = pageCode(page)
	}
	limits := fairShares(texts, codeBudget)
	sections := make([]section, 0, len(texts))
	for i, page := range snapshot.Pages {
		if limits[i] > 0 {
			sections = append(sections, section{kind: sectionCode, url: pageAddress(page), text: truncate(texts[i], limits[i])})
		}
	}
	return sections
}

func fairShares(texts []string, budget int) []int {
	order := make([]int, len(texts))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return len(texts[a]) - len(texts[b]) })
	limits := make([]int, len(texts))
	for position, index := range order {
		limits[index] = min(len(texts[index]), budget/(len(order)-position))
		budget -= limits[index]
	}
	return limits
}

func pageCode(page model.Page) string {
	var text strings.Builder
	writeList(&text, "script hosts", page.ScriptHosts)
	writeList(&text, "cookies", page.Cookies)
	for _, source := range []string{page.HTML, page.RawHTML} {
		if source == "" {
			continue
		}
		document, err := goquery.NewDocumentFromReader(strings.NewReader(source))
		if err != nil {
			continue
		}
		writeList(&text, "markers", markerWindows(source))
		writeList(&text, "script urls", attributes(document, "script[src]", "src"))
		writeList(&text, "stylesheets", attributes(document, `link[rel="stylesheet"]`, "href"))
		writeList(&text, "inline scripts", inlineScripts(document))
		break
	}
	return text.String()
}

func inlineScripts(document *goquery.Document) []string {
	var scripts []string
	document.Find("script:not([src])").Each(func(_ int, node *goquery.Selection) {
		if len(scripts) >= maxPerList {
			return
		}
		body := collapse(node.Text())
		if body == "" {
			return
		}
		scripts = append(scripts, truncate(body, maxInlineScript))
	})
	return scripts
}

func markerWindows(source string) []string {
	lowered := strings.ToLower(source)
	var windows []string
	for _, marker := range codeMarkers {
		if at := strings.Index(lowered, marker); at >= 0 {
			windows = append(windows, truncate(collapse(source[max(0, at-markerContext):]), markerWindow))
		}
	}
	return windows
}

func dateList(snapshot model.Snapshot) string {
	var text strings.Builder
	for _, page := range snapshot.Pages {
		if modified := page.ResponseHeaders["last-modified"]; modified != "" {
			fmt.Fprintf(&text, "last-modified header: %s %s\n", modified, pageAddress(page))
		}
		for _, match := range jsonLDDate.FindAllStringSubmatch(page.HTML, maxDates) {
			fmt.Fprintf(&text, "json-ld date: %s %s\n", match[1], pageAddress(page))
		}
	}
	var dated []model.Link
	for _, link := range snapshot.Links {
		if link.Lastmod != nil {
			dated = append(dated, link)
		}
	}
	slices.SortFunc(dated, func(a, b model.Link) int { return b.Lastmod.Compare(*a.Lastmod) })
	for _, link := range dated[:min(len(dated), maxSitemapDates)] {
		fmt.Fprintf(&text, "sitemap lastmod: %s %s\n", link.Lastmod.UTC().Format(time.RFC3339), link.URLNormalized)
	}
	dates := detect.FeedPostDates(snapshot.RSS)
	for _, date := range dates[:min(len(dates), maxDates)] {
		fmt.Fprintf(&text, "feed post date: %s\n", date)
	}
	return text.String()
}
