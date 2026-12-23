package tech

import (
	"sort"
	"strings"
	"sync"

	wappalyzer "github.com/projectdiscovery/wappalyzergo"
	"github.com/simonbalfe/pagelode/pkg/textmatch"
	"golang.org/x/net/html"
)

const (
	ConfidenceHigh   = "high"
	ConfidenceMedium = "medium"
)

const maxCorpusBytes = 2 << 20

type Input struct {
	URL         string
	HTML        string
	Headers     map[string]string
	Cookies     []string
	ScriptHosts []string
}

type Finding struct {
	Name       string `json:"name"`
	Category   string `json:"category"`
	Confidence string `json:"confidence"`
	Evidence   string `json:"evidence"`
}

var (
	wappalyzerOnce   sync.Once
	wappalyzerClient *wappalyzer.Wappalyze
	categoryNames    map[int]string
)

func fingerprinter() *wappalyzer.Wappalyze {
	wappalyzerOnce.Do(func() {
		client, err := wappalyzer.New()
		if err != nil {
			return
		}
		wappalyzerClient = client
		categoryNames = map[int]string{}
		for id, item := range wappalyzer.GetCategoriesMapping() {
			categoryNames[id] = item.Name
		}
	})
	return wappalyzerClient
}

var genericCategories = map[string]string{
	"Live chat":              CategoryChat,
	"Cookie compliance":      CategoryConsent,
	"Ecommerce":              CategoryEcommerce,
	"Buy now pay later":      CategoryBNPL,
	"Appointment scheduling": CategoryBooking,
	"Video players":          CategoryVideo,
	"CDN":                    CategoryCDN,
}

func Detect(input Input) []Finding {
	var findings []Finding
	findings = append(findings, fingerprint(input)...)
	findings = append(findings, matchSignatures(codeCorpus(input), widgetSignatures)...)
	findings = append(findings, protection(input, lowerHTML(input.HTML))...)
	return merge(findings)
}

func fingerprint(input Input) []Finding {
	client := fingerprinter()
	if client == nil || input.HTML == "" && len(input.Headers) == 0 {
		return nil
	}
	headers := map[string][]string{}
	for name, value := range input.Headers {
		if strings.EqualFold(name, "set-cookie") {
			continue
		}
		headers[strings.ToLower(name)] = []string{value}
	}
	for _, name := range CookieNames(input) {
		headers["set-cookie"] = append(headers["set-cookie"], strings.ToLower(name)+"=x")
	}
	var findings []Finding
	for name, info := range client.FingerprintWithCats(headers, []byte(input.HTML)) {
		var names []string
		for _, id := range info.Cats {
			if category := categoryNames[id]; category != "" {
				names = append(names, category)
			}
		}
		category := "other"
		if len(names) > 0 {
			category = genericCategory(names[0])
		}
		if _, ok := antibotTechnologies[name]; ok {
			category = CategoryAntibot
		}
		findings = append(findings, Finding{Name: name, Category: category, Confidence: ConfidenceHigh, Evidence: "wappalyzer: " + name + " (" + strings.Join(names, ", ") + ")"})
	}
	return findings
}

func genericCategory(name string) string {
	if category, ok := genericCategories[name]; ok {
		return category
	}
	var builder strings.Builder
	underscore := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			builder.WriteRune(r)
			underscore = false
			continue
		}
		if !underscore && builder.Len() > 0 {
			builder.WriteByte('_')
			underscore = true
		}
	}
	return strings.TrimSuffix(builder.String(), "_")
}

func merge(findings []Finding) []Finding {
	type key struct{ name, category string }
	index := map[key]int{}
	var merged []Finding
	for _, finding := range findings {
		k := key{nameKey(finding.Name), finding.Category}
		if at, ok := index[k]; ok {
			if finding.Confidence == ConfidenceHigh && merged[at].Confidence != ConfidenceHigh {
				merged[at].Confidence = ConfidenceHigh
				merged[at].Evidence = finding.Evidence
			}
			continue
		}
		index[k] = len(merged)
		merged = append(merged, finding)
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Category != merged[j].Category {
			return merged[i].Category < merged[j].Category
		}
		return strings.ToLower(merged[i].Name) < strings.ToLower(merged[j].Name)
	})
	return merged
}

func nameKey(name string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func Has(findings []Finding, name string) bool {
	want := nameKey(name)
	for _, finding := range findings {
		if nameKey(finding.Name) == want {
			return true
		}
	}
	return false
}

func header(headers map[string]string, name string) (string, bool) {
	if value, ok := headers[name]; ok {
		return value, true
	}
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return "", false
}

func codeCorpus(input Input) string {
	var builder strings.Builder
	for _, host := range input.ScriptHosts {
		builder.WriteString("<script src=" + host + "> ")
	}
	if input.HTML == "" {
		return textmatch.Fold(builder.String())
	}
	raw := input.HTML
	if len(raw) > maxCorpusBytes {
		raw = raw[:maxCorpusBytes]
	}
	root, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return textmatch.Fold(builder.String())
	}
	var walk func(node *html.Node)
	walk = func(node *html.Node) {
		if node == nil {
			return
		}
		if node.Type == html.ElementNode {
			builder.WriteString("<" + node.Data)
			for _, attr := range node.Attr {
				builder.WriteString(" " + attr.Key + "=\"" + attr.Val + "\"")
			}
			builder.WriteString("> ")
			if node.Data == "script" || node.Data == "style" {
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					if child.Type == html.TextNode {
						builder.WriteString(child.Data + " ")
					}
				}
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return textmatch.Fold(builder.String())
}

func snippet(text string, start int, end int) string {
	from, to := max(start-60, 0), min(end+60, len(text))
	for from > 0 && text[from]&0xC0 == 0x80 {
		from--
	}
	for to < len(text) && text[to]&0xC0 == 0x80 {
		to++
	}
	result := strings.Join(strings.Fields(text[from:to]), " ")
	if len(result) > 300 {
		result = strings.ToValidUTF8(result[:300], "")
	}
	return result
}
