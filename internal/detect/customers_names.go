package detect

import (
	"path"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
	"golang.org/x/net/html"
)

const (
	AttrCustomerNames = "customer_names"

	maxCustomerNames   = 30
	sectionAscentSteps = 5
	sectionLogoTarget  = 3
	minLogoWall        = 3
	maxFollowingBlocks = 2
	maxTextPerLogo     = 200
	maxSectionImages   = 80
	maxSectionLabel    = 60
	maxLeafLabelText   = 120
	minFileNameInText  = 3
)

const (
	labelSelector     = "h1, h2, h3, h4, h5, h6, p, span, strong, small, div"
	containerSelector = "[class*=client i], [class*=customer i], [class*=trusted i], [id*=client i], [id*=customer i], [id*=trusted i]"
	skippedSelector   = "blockquote, [class*=testimonial i], [class*=avatar i], [class*=review i], [class*=author i], [class*=partner i], [class*=integration i], [class*=investor i], [class*=press i], [class*=award i], [class*=payment i], [class*=featured i], [class*=certif i]"
)

var (
	customerLabel     = regexp.MustCompile(`\btrusted by\b|\bour (clients|customers)\b|\b(clients?|customers?) (include|list)\b|\bwho we work with\b|\bwe work with\b|\bworked with\b|\bused by\b|\bloved by\b|\bcustomers\b|\bclients\b|\bkunden\b|\bklanten\b|\bclientes\b|\bclienti\b|\bnos clients\b|\bnous font confiance\b|\bvertrauen uns\b|\bconf[ií]an en nosotros\b|\bfidano\b|לקוחות`)
	customerExcluded  = regexp.MustCompile(`partners?\b|integrations?\b|investors?\b|backed by|\bpress\b|as seen|featured in|in the news|\bmedia\b|\bawards?\b|certif|accredit|payment|\bsecurity\b|compliance|member of|supported by|funded by|sponsors?\b|technolog|\bstack\b|\bworks with\b|testimonial|reviews?\b|what .{0,30} say|stories|story|case stud|success|\bsays?\b|\bsaid\b|zeggen|disent|dicen|sagen|dizem|parola|voices?\b|t[ée]moign|testemunh|opini|\bavis\b|bewert|recensi|rese[ñn]|\blove\b|choose|feedback`)
	skippedClass      = regexp.MustCompile(`(?i)(^|[^a-z])(partners?|integrations?|investors?|press|awards?|certif\w*|payment|featured|testimonials?|reviews?|avatars?|stor(y|ies)|support)`)
	numberedName      = regexp.MustCompile(`^(.*?)[\s_-]*\d+$`)
	photoFile         = regexp.MustCompile(`(?i)\.jpe?g$`)
	customerPagePath  = regexp.MustCompile(`(?i)(^|[/_.-])(clients?|customers?|clientes|case-?stud(y|ies)|studies)([/_.-]|$)`)
	customerSelfServe = regexp.MustCompile(`(?i)(clients?|customers?)[-_]?(service|support|care|login|log-in|account|portal|area|center|centre|zone|management|experience|onboarding|relationship|engagement|retention|feedback|satisfaction|journey|data|database|insights|analytics|communication|intake|acquisition|loyalty|crm|operations)`)
)

var customerRuleConfidence = map[string]model.Confidence{
	"customer_names.case_study_title": model.ConfidenceHigh,
	"customer_names.logo_link":        model.ConfidenceHigh,
	"customer_names.logo_alt":         model.ConfidenceMedium,
	"customer_names.logo_file":        model.ConfidenceLow,
	"customer_names.logo_label":       model.ConfidenceLow,
}

type customerCandidate struct {
	name    string
	rule    string
	matched string
	label   string
	url     string
}

type logoSection struct {
	label string
	root  *goquery.Selection
	start *html.Node
}

func detectCustomerNames(snapshot model.Snapshot, findings *Findings) {
	own := companyDomain(snapshot)
	var candidates []customerCandidate
	for _, page := range contentPages(snapshot) {
		if !CustomerPage(page) {
			continue
		}
		candidates = append(candidates, logoCandidates(page, own)...)
		if hasType(page, model.PageCaseStudies) {
			candidates = append(candidates, caseStudyCandidates(page)...)
		}
	}
	var names []string
	var proofs []model.Proof
	confidence := model.ConfidenceHigh
	seen := map[string]bool{}
	for _, candidate := range candidates {
		key := alphanumeric(candidate.name)
		if seen[key] || ownName(candidate.name, own) {
			continue
		}
		seen[key] = true
		names = append(names, candidate.name)
		proofs = append(proofs, proof(candidate.rule, candidate.url, candidate.label+": "+candidate.matched, candidate.matched))
		if rule := customerRuleConfidence[candidate.rule]; rule.Rank() < confidence.Rank() {
			confidence = rule
		}
		if len(names) == maxCustomerNames {
			break
		}
	}
	if len(names) > 0 {
		findings.Set(Finding{Attribute: AttrCustomerNames, Value: names, Confidence: confidence, Method: model.MethodCode, Evidence: proofs})
	}
}

func CustomerPage(page model.Page) bool {
	for _, address := range pageURLs(page) {
		if path := urlPath(address); customerPagePath.MatchString(path) && !customerSelfServe.MatchString(path) {
			return true
		}
	}
	return false
}

func logoCandidates(page model.Page, own string) []customerCandidate {
	var candidates []customerCandidate
	nodes := map[*html.Node]bool{}
	text := ""
	doc := document(page)
	order := documentOrder(doc)
	for _, section := range customerSections(doc) {
		section.root.Find("img").Each(func(_ int, image *goquery.Selection) {
			if len(image.Nodes) == 0 || nodes[image.Nodes[0]] || skippedImage(section.root, image) {
				return
			}
			if section.start != nil && order[image.Nodes[0]] < order[section.start] {
				return
			}
			nodes[image.Nodes[0]] = true
			if candidate, ok := imageCandidate(page, image, own, &text); ok {
				candidate.label = section.label
				candidates = append(candidates, candidate)
			}
		})
	}
	candidates = dropNumberedNames(candidates)
	if len(candidates) < minLogoWall {
		return nil
	}
	return candidates
}

func documentOrder(doc *goquery.Document) map[*html.Node]int {
	order := map[*html.Node]int{}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		order[node] = len(order)
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for _, node := range doc.Nodes {
		walk(node)
	}
	return order
}

func dropNumberedNames(candidates []customerCandidate) []customerCandidate {
	stems := map[string]int{}
	for _, candidate := range candidates {
		if match := numberedName.FindStringSubmatch(candidate.name); match != nil {
			stems[strings.ToLower(match[1])]++
		}
	}
	var kept []customerCandidate
	for _, candidate := range candidates {
		if match := numberedName.FindStringSubmatch(candidate.name); match != nil && stems[strings.ToLower(match[1])] > 1 {
			continue
		}
		kept = append(kept, candidate)
	}
	return kept
}

func customerSections(doc *goquery.Document) []logoSection {
	var sections []logoSection
	doc.Find(labelSelector).Each(func(_ int, label *goquery.Selection) {
		if label.Closest(pageChrome).Length() > 0 || !labelCandidate(label) {
			return
		}
		text := elementText(label)
		if len(text) > maxSectionLabel || !customerLabel.MatchString(text) || customerExcluded.MatchString(text) {
			return
		}
		if root, ok := sectionRoot(label); ok && logoWall(root, text) {
			sections = append(sections, logoSection{label: text, root: root, start: label.Nodes[0]})
		}
	})
	doc.Find(containerSelector).Each(func(_ int, container *goquery.Selection) {
		name := goquery.NodeName(container)
		images := container.Find("img").Length()
		if name == "body" || name == "html" || container.Closest(pageChrome).Length() > 0 || images < minLogoWall || images > maxSectionImages {
			return
		}
		identity := container.AttrOr("class", "") + " " + container.AttrOr("id", "")
		if skippedClass.MatchString(identity) || !logoWall(container, "") {
			return
		}
		sections = append(sections, logoSection{label: clip(strings.TrimSpace(identity), maxSectionLabel), root: container})
	})
	return sections
}

func logoWall(root *goquery.Selection, label string) bool {
	images := root.Find("img").Length()
	return images > 0 && (len(elementText(root))-len(label))/images <= maxTextPerLogo
}

func labelCandidate(label *goquery.Selection) bool {
	if headingLevel(label) > 0 {
		return true
	}
	return label.Children().Length() == 0 && len(label.Text()) <= maxLeafLabelText
}

func headingLevel(selection *goquery.Selection) int {
	name := goquery.NodeName(selection)
	if len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' {
		return int(name[1] - '0')
	}
	return 0
}

func sectionRoot(label *goquery.Selection) (*goquery.Selection, bool) {
	current := label
	for step := 0; step < sectionAscentSteps && current.Find("img").Length() < sectionLogoTarget; step++ {
		parent := current.Parent()
		if parent.Length() == 0 || goquery.NodeName(parent) == "body" || goquery.NodeName(parent) == "html" || crowded(parent, label) {
			break
		}
		current = parent
	}
	if current.Find("img").Length() == 0 {
		if following, ok := followingLogos(label); ok {
			current = following
		}
	}
	count := current.Find("img").Length()
	identity := current.AttrOr("class", "") + " " + current.AttrOr("id", "")
	return current, count > 0 && count <= maxSectionImages && !skippedClass.MatchString(identity)
}

func followingLogos(label *goquery.Selection) (*goquery.Selection, bool) {
	current := label
	for step := 0; step < sectionAscentSteps; step++ {
		next := current.Next()
		for block := 0; block < maxFollowingBlocks && next.Length() > 0; block++ {
			if next.Find("img").Length() > 0 {
				return next, next.Find("img").Length() >= sectionLogoTarget && !crowded(next, label)
			}
			if next.Find("h1, h2, h3, h4, h5, h6").Length() > 0 {
				return nil, false
			}
			next = next.Next()
		}
		parent := current.Parent()
		if parent.Length() == 0 || goquery.NodeName(parent) == "body" || goquery.NodeName(parent) == "html" {
			break
		}
		current = parent
	}
	return nil, false
}

func crowded(parent *goquery.Selection, label *goquery.Selection) bool {
	level := headingLevel(label)
	found := false
	parent.Find("h1, h2, h3, h4, h5, h6").EachWithBreak(func(_ int, heading *goquery.Selection) bool {
		if heading.Nodes[0] == label.Nodes[0] {
			return true
		}
		found = (level > 0 && headingLevel(heading) <= level) || customerExcluded.MatchString(elementText(heading))
		return !found
	})
	return found
}

func skippedImage(root *goquery.Selection, image *goquery.Selection) bool {
	closest := image.Closest(skippedSelector)
	return closest.Length() > 0 && root.Find(skippedSelector).IsSelection(closest)
}

func imageCandidate(page model.Page, image *goquery.Selection, own string, text *string) (customerCandidate, bool) {
	candidate := customerCandidate{url: pageURL(page)}
	if notCustomerText(path.Base(imageSource(image))) {
		return candidate, false
	}
	anchor := image.Closest("a")
	for _, source := range []struct {
		rule  string
		value string
	}{
		{"customer_names.logo_alt", image.AttrOr("alt", "")},
		{"customer_names.logo_label", image.AttrOr("title", "")},
		{"customer_names.logo_label", image.AttrOr("aria-label", "")},
		{"customer_names.logo_label", anchor.AttrOr("aria-label", "")},
		{"customer_names.logo_label", anchor.AttrOr("title", "")},
	} {
		if name, ok := cleanLogoText(source.value); ok && !notCustomerText(source.value) {
			candidate.name, candidate.rule, candidate.matched = name, source.rule, strings.TrimSpace(source.value)
			return candidate, true
		}
	}
	src := imageSource(image)
	if name, file, ok := nameFromFile(src); ok && logoFile(file) && namedInText(page, name, text) {
		candidate.name, candidate.rule, candidate.matched = name, "customer_names.logo_file", file
		return candidate, true
	}
	if name, host, ok := nameFromLink(pageURL(page), anchor.AttrOr("href", ""), own); ok {
		candidate.name, candidate.rule, candidate.matched = name, "customer_names.logo_link", host
		return candidate, true
	}
	return candidate, false
}

func logoFile(file string) bool {
	return !photoFile.MatchString(file) || strings.Contains(strings.ToLower(file), "logo")
}

func notCustomerText(text string) bool {
	return skippedClass.MatchString(text) || customerLabel.MatchString(strings.ToLower(text))
}

func imageSource(image *goquery.Selection) string {
	for _, attribute := range []string{"src", "data-src", "data-lazy-src", "data-original"} {
		if value := strings.TrimSpace(image.AttrOr(attribute, "")); value != "" && !strings.HasPrefix(value, "data:") {
			return value
		}
	}
	return ""
}

func namedInText(page model.Page, name string, text *string) bool {
	if *text == "" {
		*text = alphanumeric(pageText(page))
	}
	key := alphanumeric(name)
	return len(key) >= minFileNameInText && strings.Contains(*text, key)
}
