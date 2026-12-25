package llm

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	fieldIntegrations = "integration_names"

	extractionName     = "company_extraction"
	maxIntegrationPage = 2
	minLabelLength     = 5
)

var (
	integrationCue     = regexp.MustCompile(`(?i)integrat|connect|sync|works? with|plug-?in|compatible|add-?on|zapier|\bapi\b|import|export`)
	genericIntegration = regexp.MustCompile(`(?i)^(?:the\s+)?(?:erps?|crms?|cms|otas?|scada|plcs?|pos|apis?|saas|hmis?|dcs|mes|wms|his|psim|simrs|ehr|emr|lms|hris|iot|android|ios|windows|macos|linux)(?:\s*(?:&|/|and)\s*(?:erps?|crms?|cms|scada|plcs?|hmis?|dcs|mes|wms|his|psim|simrs|ehr|emr|lms|hris|iot))*$|\b(?:gateways?|providers?|agencies|platforms|systems?|tools|software|apps|services|portals|channels|processors)\b\s*(?:\(.*\))?$|\s(?:or|and)\s.*\bsystems?$`)
)

var extractionFields = []string{fieldIntegrations}

var extractionSources = map[string][]string{
	fieldIntegrations: {model.PageHome, model.PageProducts, model.PageIntegrations},
}

var extractionCues = map[string]*regexp.Regexp{
	fieldIntegrations: regexp.MustCompile(`(?i)integrat|works? with|connects? (to|with)|plug-?ins?\b|zapier|marketplace`),
}

var extractionDefinitions = map[string]string{
	fieldIntegrations: "Third-party products or platforms that the input says this company's own product integrates with, connects to, syncs with, imports from or has a plugin for, for example Salesforce, QuickBooks, Shopify or Zapier. The quote must show the integration wording. Exclude customers, press logos, social networks, advertising platforms the company only manages for clients, meeting or chat tools offered for talking to clients, sign-in options, generic categories such as payment gateways, CRMs, ERPs or travel agencies, products the company only sells, installs or sets up for its customers, and the company's own products.",
}

const extractionSystem = `You extract facts from a company's own website pages. Answer only from the input; do not use outside knowledge.
Every quote must be copied character for character from the input, with no paraphrasing, no ellipses and no added punctuation.
Return only the requested fields.

Fields:
%s`

type integrationItem struct {
	Name  string `json:"name"`
	Quote string `json:"quote"`
}

type extractionOutput struct {
	Integrations []integrationItem `json:"integrations"`
}

func (c *Client) extract(ctx context.Context, snapshot model.Snapshot, findings *detect.Findings, fields []string) error {
	if len(fields) == 0 {
		return nil
	}
	input := buildExtractionBundle(snapshot, fields, c.budget())
	if input.content == "" {
		return nil
	}
	var output extractionOutput
	if err := c.complete(ctx, extractionPrompt(fields, input), &output); err != nil {
		return err
	}
	applyExtraction(findings, output, fields, input, ownLabel(snapshot))
	return nil
}

func extractionNeeded(snapshot model.Snapshot) []string {
	var fields []string
	for _, field := range extractionFields {
		if extractionCues[field].MatchString(sourceText(snapshot, extractionSources[field])) {
			fields = append(fields, field)
		}
	}
	return fields
}

func sourceText(snapshot model.Snapshot, types []string) string {
	var text strings.Builder
	for _, pageType := range types {
		for _, page := range extractionPages(snapshot, pageType) {
			text.WriteString(cleanMarkdown(page.Markdown))
			text.WriteString("\n")
		}
	}
	return text.String()
}

func extractionPages(snapshot model.Snapshot, pageType string) []model.Page {
	var pages []model.Page
	for _, page := range pagesOf(snapshot, pageType, maxIntegrationPage) {
		if pageType != model.PageIntegrations || !detect.ExcludedIntegrationSource(page) {
			pages = append(pages, page)
		}
	}
	return pages
}

func buildExtractionBundle(snapshot model.Snapshot, fields []string, budget int) bundle {
	wanted := map[string]bool{}
	for _, field := range fields {
		for _, pageType := range extractionSources[field] {
			wanted[pageType] = true
		}
	}
	var pages []bundlePage
	seen := map[string]bool{}
	for _, pageType := range []string{model.PageHome, model.PageAbout, model.PageIntegrations, model.PageProducts} {
		if !wanted[pageType] {
			continue
		}
		for _, page := range extractionPages(snapshot, pageType) {
			address := pageURL(page)
			if seen[address] {
				continue
			}
			seen[address] = true
			pages = append(pages, bundlePage{page: page, header: fmt.Sprintf("## Page: %s (%s)\n", pageType, address), text: cleanMarkdown(page.Markdown)})
		}
	}
	pages = dropRepeatedLines(pages)
	fitPages(pages, budget, 0)
	var content strings.Builder
	result := bundle{}
	for _, entry := range pages {
		if entry.text == "" {
			continue
		}
		if result.home == "" {
			result.home = pageURL(entry.page)
		}
		content.WriteString(entry.header)
		content.WriteString(entry.text)
		content.WriteString("\n\n")
		result.sections = append(result.sections, section{url: pageURL(entry.page), text: collapse(entry.text)})
	}
	result.content = content.String()
	return result
}

func extractionPrompt(fields []string, input bundle) prompt {
	var lines strings.Builder
	properties := map[string]any{}
	for _, field := range fields {
		fmt.Fprintf(&lines, "- %s: %s\n", extractionKey(field), extractionDefinitions[field])
		properties[extractionKey(field)] = extractionSchema(field)
	}
	required := make([]string, 0, len(fields))
	for _, field := range fields {
		required = append(required, extractionKey(field))
	}
	return prompt{name: extractionName, system: fmt.Sprintf(extractionSystem, lines.String()), user: input.content, schema: object(properties, required)}
}

func extractionKey(field string) string {
	switch field {
	case fieldIntegrations:
		return "integrations"
	}
	return field
}

func extractionSchema(field string) map[string]any {
	text := map[string]any{"type": "string"}
	switch field {
	case fieldIntegrations:
		return map[string]any{"type": "array", "items": object(map[string]any{"name": text, "quote": text}, []string{"name", "quote"})}
	}
	return map[string]any{"type": "array", "items": text}
}

func ownLabel(snapshot model.Snapshot) string {
	label, _, _ := strings.Cut(strings.TrimPrefix(strings.ToLower(snapshot.Site.FinalDomain), "www."), ".")
	return label
}

func applyExtraction(findings *detect.Findings, output extractionOutput, fields []string, input bundle, label string) {
	for _, field := range fields {
		switch field {
		case fieldIntegrations:
			applyIntegrations(findings, output.Integrations, input, label)
		}
	}
}

type namedQuote struct {
	name  string
	quote string
}

func verifiedNames(attribute string, items []namedQuote, input bundle) ([]string, []model.Proof) {
	var names []string
	var evidence []model.Proof
	seen := map[string]bool{}
	for _, item := range items {
		name := collapse(item.name)
		key := strings.ToLower(name)
		if name == "" || seen[key] || !strings.Contains(strings.ToLower(collapse(item.quote)), key) {
			continue
		}
		proofs := input.verify(attribute, []string{item.quote})
		if len(proofs) == 0 {
			continue
		}
		seen[key] = true
		names = append(names, name)
		evidence = append(evidence, proofs...)
	}
	return names, evidence
}

func ownProduct(name string, label string) bool {
	squashed := strings.ToLower(strings.ReplaceAll(name, " ", ""))
	for _, part := range append(strings.Split(label, "-"), strings.ReplaceAll(label, "-", "")) {
		if len(part) >= minLabelLength && strings.Contains(squashed, part) {
			return true
		}
	}
	return false
}

func applyIntegrations(findings *detect.Findings, items []integrationItem, input bundle, label string) {
	named := make([]namedQuote, 0, len(items))
	for _, item := range items {
		if integrationCue.MatchString(item.Quote) && !genericIntegration.MatchString(strings.TrimSpace(item.Name)) && !ownProduct(item.Name, label) {
			named = append(named, namedQuote{name: item.Name, quote: item.Quote})
		}
	}
	names, evidence := verifiedNames(fieldIntegrations, named, input)
	if len(names) == 0 {
		return
	}
	if existing, ok := findings.Get(fieldIntegrations); ok {
		if kept, isList := existing.Value.([]string); isList && len(kept) > 0 {
			names, evidence = mergeNames(kept, existing.Evidence, names, evidence)
			if len(names) == len(kept) {
				return
			}
		}
	}
	findings.Replace(detect.Finding{Attribute: fieldIntegrations, Value: names, Confidence: model.ConfidenceMedium, Method: model.MethodLLM, Evidence: evidence})
}

func mergeNames(kept []string, keptEvidence []model.Proof, added []string, addedEvidence []model.Proof) ([]string, []model.Proof) {
	seen := map[string]bool{}
	merged := append([]string(nil), kept...)
	for _, name := range kept {
		seen[strings.ToLower(name)] = true
	}
	for _, name := range added {
		if !seen[strings.ToLower(name)] {
			seen[strings.ToLower(name)] = true
			merged = append(merged, name)
		}
	}
	return merged, append(append([]model.Proof(nil), keptEvidence...), addedEvidence...)
}
