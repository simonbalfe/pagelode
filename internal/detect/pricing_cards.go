package detect

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

var (
	planCustom       = regexp.MustCompile(`(?i)\bcustom\b|\bcontact\s+(us|sales)\b|\blet'?s\s+talk\b|\btalk\s+to\s+(our\s+)?sales\b|\bget\s+a\s+quote\b|\brequest\s+a\s+quote\b|\bpricing\s+available\s+on\s+request\b`)
	planFree         = regexp.MustCompile(`(?i)\bfree\b`)
	planTrial        = regexp.MustCompile(`(?i)\btrial\b|\b\d+[\s-]days?\b`)
	planNameClass    = regexp.MustCompile(`(?i)title|name|plan|tier|heading`)
	pricingRemove    = regexp.MustCompile(`(?i)line-through|strikethrough|strike|crossed|old-price|was-price|compare-at|original-price|price--old|regular-price|\bfaqs?\b|faq-|faq_|-faq|_faq|accordion-faq|add-?ons?\b|addon`)
	pricingSkipBlock = regexp.MustCompile(`(?i)^\s*(faqs?|frequently asked questions|common questions|questions\??|pricing faqs?|add[\s-]?ons?|extras|optional extras|optional add[\s-]?ons?)\b`)
	planPlaceholder  = regexp.MustCompile(`(?i)\blorem\W+ipsum\b|\bdolor\W+sit\W+amet\b|\bconsectetur\W+adipiscing\b|\bbehind\W+the\W+word\W+mountains\b|\bpricing tables? style\b`)
)

type planCard struct {
	Name     string
	Text     string
	Price    *priceMatch
	Free     bool
	Trial    bool
	Custom   bool
	Source   string
	Label    string
	Monthly  bool
	Derived  bool
	Usage    bool
	Low      float64
	High     float64
	Currency string
}

func planCards(raw string) []planCard {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		return nil
	}
	prunePricing(doc)
	body := doc.Find("body")
	if body.Length() == 0 {
		return nil
	}
	containers := map[*html.Node]bool{}
	members := map[*html.Node]bool{}
	var cards []planCard
	for _, leaf := range priceLeaves(body.Nodes[0]) {
		if insideAny(leaf, members) {
			continue
		}
		container, group := cardGroup(leaf)
		if container == nil || containers[container] {
			continue
		}
		containers[container] = true
		for _, member := range group {
			members[member] = true
			if card, ok := buildCard(member); ok {
				cards = append(cards, card)
			}
		}
	}
	return cards
}

func prunePricing(doc *goquery.Document) {
	doc.Find("script, style, noscript, template, svg, s, del, strike").Remove()
	doc.Find("[style]").FilterFunction(func(_ int, selection *goquery.Selection) bool {
		return strings.Contains(strings.ReplaceAll(lowerAttr(selection, "style"), " ", ""), "line-through")
	}).Remove()
	doc.Find("[class], [id]").FilterFunction(func(_ int, selection *goquery.Selection) bool {
		return pricingRemove.MatchString(lowerAttr(selection, "class") + " " + lowerAttr(selection, "id"))
	}).Remove()
	doc.Find("details").FilterFunction(func(_ int, selection *goquery.Selection) bool {
		return strings.HasSuffix(strings.TrimSpace(selection.Find("summary").First().Text()), "?")
	}).Remove()
	doc.Find("h1, h2, h3, h4, h5, h6").Each(func(_ int, heading *goquery.Selection) {
		if heading.Parent().Length() == 0 || !pricingSkipBlock.MatchString(normalize(heading.Text())) {
			return
		}
		if section := heading.Closest("section"); section.Length() > 0 && section.Find("h1, h2, h3, h4, h5, h6").First().IsSelection(heading) {
			section.Remove()
			return
		}
		heading.NextAll().Remove()
		heading.Remove()
	})
}

func priceLeaves(root *html.Node) []*html.Node {
	var leaves []*html.Node
	seen := map[*html.Node]bool{}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && skipText(node.Data) {
			return
		}
		if node.Type == html.TextNode && strings.ContainsAny(node.Data, "0123456789") {
			if element := priceElement(node); element != nil && !seen[element] {
				seen[element] = true
				leaves = append(leaves, element)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return leaves
}

func priceElement(text *html.Node) *html.Node {
	element := text.Parent
	for range 4 {
		if element == nil || element.Type != html.ElementNode {
			return nil
		}
		if pricePattern.MatchString(nodeText(element)) {
			return element
		}
		element = element.Parent
	}
	return nil
}

func insideAny(node *html.Node, set map[*html.Node]bool) bool {
	for current := node; current != nil; current = current.Parent {
		if set[current] {
			return true
		}
	}
	return false
}

func cardGroup(leaf *html.Node) (*html.Node, []*html.Node) {
	node := leaf
	for range 14 {
		parent := node.Parent
		if parent == nil || parent.Type != html.ElementNode || parent.Data == "html" || node.Data == "body" {
			return nil, nil
		}
		var group []*html.Node
		for _, sibling := range similarSiblings(node) {
			if planLike(sibling) {
				group = append(group, sibling)
			}
		}
		if len(group) >= 2 && slices.Contains(group, node) {
			return parent, group
		}
		node = parent
	}
	return nil, nil
}

func similarSiblings(node *html.Node) []*html.Node {
	classes := classSet(node)
	var siblings []*html.Node
	for sibling := node.Parent.FirstChild; sibling != nil; sibling = sibling.NextSibling {
		if sibling.Type != html.ElementNode || sibling.Data != node.Data {
			continue
		}
		other := classSet(sibling)
		if len(classes) == 0 && len(other) == 0 {
			siblings = append(siblings, sibling)
			continue
		}
		for name := range other {
			if classes[name] {
				siblings = append(siblings, sibling)
				break
			}
		}
	}
	return siblings
}

func classSet(node *html.Node) map[string]bool {
	set := map[string]bool{}
	for _, attribute := range node.Attr {
		if attribute.Key == "class" {
			for _, name := range strings.Fields(attribute.Val) {
				set[name] = true
			}
		}
	}
	return set
}

func planLike(node *html.Node) bool {
	text := nodeText(node)
	count := len(strings.Fields(text))
	if count < 2 || count > 500 {
		return false
	}
	if !pricePattern.MatchString(text) && !planCustom.MatchString(text) && !planFree.MatchString(text) {
		return false
	}
	return hasPlanShape(node)
}

func hasPlanShape(node *html.Node) bool {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if planControl(child) || planNameClassed(child) || hasPlanShape(child) {
			return true
		}
	}
	return false
}

func planControl(node *html.Node) bool {
	switch node.Data {
	case "h1", "h2", "h3", "h4", "h5", "h6", "button", "a", "th":
		return true
	case "input":
		for _, attribute := range node.Attr {
			if attribute.Key == "type" && (attribute.Val == "submit" || attribute.Val == "button") {
				return true
			}
		}
	}
	return false
}

func buildCard(node *html.Node) (planCard, bool) {
	text := normalize(nodeText(node))
	if planPlaceholder.MatchString(text) {
		return planCard{}, false
	}
	card := planCard{Name: planName(node, text), Text: text}
	matches := pricesIn(text)
	if price := primaryPrice(matches); price != nil {
		if price.Period == "" && !priceOneOffUnit.MatchString(text[price.End:]) && !priceForPrefix.MatchString(text[:price.Start]) {
			if period := periodOf(text); period != "year" {
				price.Period = period
			}
		}
		card.Price = price
		card.Usage = price.Usage
		card.applyPeriod()
		if price.High == 0 {
			card.Free = true
		}
	} else if planCustom.MatchString(text) {
		card.Custom = true
	} else if planFree.MatchString(text) {
		card.Free = true
	} else {
		return card, false
	}
	card.Trial = card.Free && planTrial.MatchString(text)
	return card, true
}

func (card *planCard) applyPeriod() {
	price := card.Price
	card.Low, card.High, card.Currency = price.Low, price.High, price.Currency
	card.Monthly, card.Derived = false, false
	switch price.Period {
	case "month":
		card.Monthly = true
	case "year":
		card.Monthly, card.Derived = true, true
		card.Low, card.High = price.Low/12, price.High/12
	}
}

func primaryPrice(matches []priceMatch) *priceMatch {
	if len(matches) == 0 {
		return nil
	}
	ranked := append([]priceMatch{}, matches...)
	sort.SliceStable(ranked, func(a, b int) bool {
		return priceRank(ranked[a]) < priceRank(ranked[b])
	})
	chosen := ranked[0]
	if priceRank(chosen) >= 3 {
		chosen = firstPlainPrice(matches)
	}
	return &chosen
}

func firstPlainPrice(matches []priceMatch) priceMatch {
	for _, match := range matches {
		if !match.Usage {
			return match
		}
	}
	return matches[0]
}

func priceRank(match priceMatch) int {
	switch {
	case match.Usage:
		return 4
	case match.Period == "month" && !match.AnnualBilled:
		return 0
	case match.Period == "month":
		return 1
	case match.Period == "year":
		return 2
	}
	return 3
}

func planName(node *html.Node, text string) string {
	name, ok := headingName(node)
	if !ok {
		name, ok = classedName(node)
	}
	if !ok {
		fields := strings.Fields(text)
		name = strings.Join(fields[:min(3, len(fields))], " ")
	}
	name = strings.TrimSpace(name)
	if len(name) > 60 {
		name = strings.ToValidUTF8(name[:60], "")
	}
	return name
}

func headingName(node *html.Node) (string, bool) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		switch child.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6", "th":
			return nodeText(child), true
		}
		if name, ok := headingName(child); ok {
			return name, true
		}
	}
	return "", false
}

func classedName(node *html.Node) (string, bool) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if planNameClassed(child) {
			if candidate := nodeText(child); candidate != "" && !pricePattern.MatchString(candidate) {
				return candidate, true
			}
		}
		if name, ok := classedName(child); ok {
			return name, true
		}
	}
	return "", false
}

func planNameClassed(node *html.Node) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == "class" && planNameClass.MatchString(attribute.Val) {
			return true
		}
	}
	return false
}

func PlaceholderText(text string) bool {
	return planPlaceholder.MatchString(text)
}
