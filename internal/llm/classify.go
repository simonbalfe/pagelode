package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

var definitions = map[string]string{
	detect.AttrBusinessModel: "Who pays. B2B = businesses pay; B2C = consumers pay for a service, or for goods sold through retailers and resellers; D2C = a brand that makes or designs its own consumer products and sells them straight to consumers through its own store; B2B2C = sells to businesses that in turn serve consumers who use the product directly; Marketplace = runs a two-sided platform where independent sellers, hosts or providers transact with buyers (app stores and plugin directories do not count). Choose Marketplace when that platform is the core business, and D2C over B2C when the company sells its own branded products directly. Organisations that serve individuals or the public are B2C: restaurants, clinics, schools, charities, churches, clubs, salons, gyms, hotels, and trades working for homeowners. value is the primary model; null only when the input shows nothing about what the company does.",
	detect.AttrAINative:      "The company's main product is itself an AI system, such as an AI model, an AI agent product or machine-learning software. False for agencies, consultancies, trainers and resellers that offer AI services, for software that adds AI features to another main purpose, and for AI mentioned only in marketing. An AI-powered or AI-driven platform for another job (scheduling, estate planning, video analytics) is is_ai_enabled, not AI-native, unless the input presents the AI itself (a model, agent, assistant or copilot) as the product. True needs a quote saying the product itself is AI.",
	detect.AttrAIEnabled:     "A product feature materially uses AI/ML; always true when is_ai_native is true. Generic buzzwords without a concrete AI feature do not count.",
	detect.AttrIndustries:    "Industries of the business customers the input says the company sells to, mapped onto the fixed taxonomy only, most frequent first. Include every sector the input names as a customer or client group: sentences like we serve, we work with or trusted by, the Industries page, case study titles, customer names, portfolio and testimonial clients described by type (a restaurant, a therapy office, a law firm), and industries_of_customers_raw_labels in the rule signals. When the input says it serves every sector or lists many sectors, list all of them, including sector lists written as from X to Y, experience in X, Y or Z, sectors such as, or for X, Y and Z. A company that builds software, websites, marketing or other services for named sectors serves those sectors: a developer of healthcare, education and finance software serves Healthcare, Education and Financial Services. Map each named sector to the closest taxonomy name (restaurants, bars, hotels and resorts to Hospitality & Food Services; boutiques, retailers and shops to Retail & E-commerce; mines and quarries to Mining; oil, gas and petroleum to Oil & Gas; colleges, schools and universities to Education; municipal, public or council clients to Government & Public Sector; farmers and producers to Agriculture & Forestry; electronics and machine builders to Manufacturing). Do not infer customer industries from what the company sells or from its own industry: a CNC software company is not serving Life Sciences, an electrical contractor is not serving Construction unless the input says so. The company's own industry is not a customer industry, and neither are its suppliers or partners. A clinic, restaurant, cafe, salon, gym, shop, school or veterinary practice serving the public, a consumer brand, a hotel or a tour operator gets an empty list. Empty list when customers are only consumers, are not industry-specific, or the input does not name them.",
	detect.AttrCompanyType:   "What the company mainly sells, judged by its main revenue source, one value from: " + strings.Join(CompanyTypes, "; ") + ". Agency = marketing, creative, design or development agencies; Consulting = advisory firms; IT Services & MSP = managed IT, hosting and implementation providers; D2C Brand = a brand selling its own products through its own store; E-commerce Store = an online reseller; Local Services = trades, salons, repair and similar neighbourhood services; Nonprofit = charities, associations, clubs and churches. value is the best-supported type; null only when the input shows nothing about what the company does.",
	detect.AttrICPDepts:      "Departments inside customer companies that buy or use what the company sells, subset of: " + strings.Join(Departments, "; ") + ". Include every department that clearly applies, including departments implied by the offering: a marketing agency's customers have Marketing; cyber security training has IT; logistics consulting has Operations; CFO or bookkeeping services have Finance; a software development agency's customers have Engineering and Product; legal or forensic consulting for attorneys has Legal. Empty list only when the company sells only to consumers or the input says nothing about business customers.",
	detect.AttrICPTitles:     "Roles of the people the company targets as buyers or users, as named in the input: job titles, professions and persona groups (for example CFOs, developers, QA teams, real estate agents, business owners, founders, homeowners, investors, students, athletes, franchisees). Only people the input says the company serves, sells to, trains, hires for or builds for. Not its own staff, team members, founders, authors or partners, not people quoted in testimonials, not organisations (businesses, companies, nonprofits, schools), and not bare customers, clients, consumers, users, people or partners. Each item is {title, source}: title in English and plural, translated when the input is in another language (Hundeführer gives dog handlers, profissionais gives professionals); keep the role noun the input uses (road cyclists, not road cycling guests). source is the exact words naming that role, copied character for character from the input. Most prominent first, at most 8. evidence_quotes may be empty. Empty list when the input names none.",
	detect.AttrICPRegions:    "Regions the company sells into or serves, subset of: " + strings.Join(Regions, "; ") + ". Use locations served, offices, languages and currencies the input shows; icp_regions_hints in the rule signals (domain_tld, domain_country, site_languages, hreflang, currencies, phone_country) are hints. Global only when the input says it serves customers worldwide or names customers on several continents; international, abroad, export or a global slogan alone is not Global. Empty list when nothing indicates a region.",
	detect.AttrMainlyCrypto:  "Crypto, blockchain or web3 is the company's core business, including non-software businesses such as mining, crypto ATMs, exchanges and accounting firms specialising in crypto. False when it only accepts crypto payments, lists crypto among many topics or writes blog posts about crypto. True needs a quote that names a crypto term.",
}

const classificationName = "company_classification"

const classifySystem = `You classify a company from its own website content. Answer only from the input; do not use outside knowledge.
Judge the company by what it sells, not by topics its blog, clients or partners mention.
For yes/no and list attributes, false or an empty list is correct when the input does not clearly support the value; never guess. business_model and company_type take the best-supported value whenever the input shows what the company does.
Every positive answer needs a quote that supports it on its own.
The input starts with the list of requested attributes; answer exactly those.
For every requested attribute return {value, confidence, evidence_quotes}.
confidence: "high" when the input states it explicitly, "medium" when strongly implied, "low" when it is a guess.
evidence_quotes: 1 to 3 short quotes copied character for character from the input (no paraphrasing, no ellipses, no added punctuation); an empty array when nothing in the input supports the value.

Definitions:
%s
Industry taxonomy (use these exact names): %s.

When integrations is requested, return it as a list of {name, quote}, where quote is copied character for character from the input: %s`

type attributeOutput struct {
	Value          json.RawMessage `json:"value"`
	Confidence     string          `json:"confidence"`
	EvidenceQuotes []string        `json:"evidence_quotes"`
}

func (c *Client) Classify(ctx context.Context, snapshot model.Snapshot, findings *detect.Findings) error {
	if c == nil {
		return nil
	}
	scan, remaining, ok := pending(snapshot, findings)
	if !ok {
		return nil
	}
	fields := extractionNeeded(snapshot)
	var firstErr error
	if len(remaining) > 0 {
		firstErr = c.classify(ctx, snapshot, findings, scan, remaining, fields)
	} else {
		firstErr = c.extract(ctx, snapshot, findings, fields)
	}
	return errors.Join(firstErr, c.decide(ctx, snapshot, findings))
}

func pending(snapshot model.Snapshot, findings *detect.Findings) (detect.AIScan, []string, bool) {
	if _, ok := homePage(snapshot); !ok {
		return detect.AIScan{}, nil, false
	}
	scan := detect.ScanAI(snapshot)
	var remaining []string
	for _, attribute := range detect.ClassifiedAttributes {
		finding, found := findings.Get(attribute)
		if found && finding.Confidence == model.ConfidenceHigh {
			continue
		}
		if attribute == detect.AttrMainlyCrypto && found {
			continue
		}
		remaining = append(remaining, attribute)
	}
	return scan, remaining, true
}

var classificationSystem = func() string {
	var lines strings.Builder
	for _, attribute := range detect.ClassifiedAttributes {
		fmt.Fprintf(&lines, "- %s: %s\n", attribute, definitions[attribute])
	}
	return fmt.Sprintf(classifySystem, lines.String(), strings.Join(Industries, "; "), extractionDefinitions[fieldIntegrations])
}()

func (c *Client) classificationPrompt(snapshot model.Snapshot, findings *detect.Findings, scan detect.AIScan, remaining []string, fields []string) (prompt, bundle, error) {
	input, err := buildBundle(snapshot, findings, scan, c.budget(), slices.Contains(fields, fieldIntegrations))
	if err != nil {
		return prompt{}, bundle{}, err
	}
	properties := map[string]any{}
	requested := append([]string(nil), remaining...)
	for _, attribute := range remaining {
		properties[attribute] = attributeSchema(attribute)
	}
	for _, field := range fields {
		properties[extractionKey(field)] = extractionSchema(field)
		requested = append(requested, extractionKey(field))
	}
	user := "Requested: " + strings.Join(requested, ", ") + "\n\n" + input.content
	return prompt{name: classificationName, system: classificationSystem, user: user, schema: object(properties, requested)}, input, nil
}

func (c *Client) classify(ctx context.Context, snapshot model.Snapshot, findings *detect.Findings, scan detect.AIScan, remaining []string, fields []string) error {
	request, input, err := c.classificationPrompt(snapshot, findings, scan, remaining, fields)
	if err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := c.complete(ctx, request, &raw); err != nil {
		return err
	}
	output, extraction, err := splitOutput(raw, fields)
	if err != nil {
		return err
	}
	applyExtraction(findings, extraction, fields, input, ownLabel(snapshot))
	decoded, err := decodeOutputs(output, remaining, input)
	if err != nil {
		return err
	}
	requireNativeQuote(decoded)
	nativeNeedsProduct(decoded, findings)
	requireCryptoQuote(decoded)
	nativeImpliesEnabled(decoded)
	setClassified(findings, decoded)
	return nil
}

func splitOutput(raw map[string]json.RawMessage, fields []string) (map[string]attributeOutput, extractionOutput, error) {
	output := make(map[string]attributeOutput, len(raw))
	var extraction extractionOutput
	for name, value := range raw {
		if slices.ContainsFunc(fields, func(field string) bool { return extractionKey(field) == name }) {
			if err := json.Unmarshal(value, &extraction.Integrations); err != nil {
				return nil, extractionOutput{}, fmt.Errorf("llm: decode %s: %w", name, err)
			}
			continue
		}
		var attribute attributeOutput
		if err := json.Unmarshal(value, &attribute); err != nil {
			return nil, extractionOutput{}, fmt.Errorf("llm: decode %s: %w", name, err)
		}
		output[name] = attribute
	}
	return output, extraction, nil
}

func requireNativeQuote(decoded map[string]decodedAttribute) {
	native, ok := decoded[detect.AttrAINative]
	if !ok || native.value != true {
		return
	}
	if native.confidence != model.ConfidenceLow && slices.ContainsFunc(native.evidence, func(evidence model.Proof) bool {
		return detect.MentionsAI(evidence.Matched)
	}) {
		return
	}
	decoded[detect.AttrAINative] = decodedAttribute{value: false, confidence: model.ConfidenceMedium}
}

var serviceCompanyTypes = []string{"Agency", "Consulting", "IT Services & MSP", "Professional Services", "Staffing & Recruiting", "Education & Training"}

func nativeNeedsProduct(decoded map[string]decodedAttribute, findings *detect.Findings) {
	native, ok := decoded[detect.AttrAINative]
	if !ok || native.value != true {
		return
	}
	kind, decided := decoded[detect.AttrCompanyType]
	companyType, _ := kind.value.(string)
	if !decided {
		companyType, _ = signal(findings, detect.AttrCompanyType).(string)
	}
	if slices.Contains(serviceCompanyTypes, companyType) {
		decoded[detect.AttrAINative] = decodedAttribute{value: false, confidence: model.ConfidenceMedium}
	}
}

func requireCryptoQuote(decoded map[string]decodedAttribute) {
	crypto, ok := decoded[detect.AttrMainlyCrypto]
	if !ok || crypto.value != true {
		return
	}
	if crypto.confidence != model.ConfidenceLow && slices.ContainsFunc(crypto.evidence, func(evidence model.Proof) bool {
		return detect.MentionsCrypto(evidence.Snippet)
	}) {
		return
	}
	decoded[detect.AttrMainlyCrypto] = decodedAttribute{value: false, confidence: model.ConfidenceMedium}
}

func decodeOutputs(output map[string]attributeOutput, remaining []string, input bundle) (map[string]decodedAttribute, error) {
	for name := range output {
		if !slices.Contains(remaining, name) {
			return nil, fmt.Errorf("llm: unexpected attribute %q in output", name)
		}
	}
	decoded := make(map[string]decodedAttribute, len(remaining))
	for _, attribute := range remaining {
		raw, ok := output[attribute]
		if !ok {
			return nil, fmt.Errorf("llm: output missing attribute %q", attribute)
		}
		value, err := decodeAttribute(attribute, raw, input)
		if err != nil {
			return nil, err
		}
		decoded[attribute] = value
	}
	return decoded, nil
}

func nativeImpliesEnabled(decoded map[string]decodedAttribute) {
	native, ok := decoded[detect.AttrAINative]
	if !ok || native.value != true {
		return
	}
	if enabled, requested := decoded[detect.AttrAIEnabled]; !requested || enabled.value != true {
		decoded[detect.AttrAIEnabled] = decodedAttribute{value: true, confidence: native.confidence, evidence: native.evidence}
	}
}

func setClassified(findings *detect.Findings, decoded map[string]decodedAttribute) {
	for _, attribute := range detect.ClassifiedAttributes {
		value, ok := decoded[attribute]
		if !ok {
			continue
		}
		if value.value == nil {
			continue
		}
		findings.Set(detect.Finding{Attribute: attribute, Value: value.value, Confidence: value.confidence, Method: model.MethodLLM, Evidence: value.evidence})
	}
}

func attributeSchema(attribute string) map[string]any {
	properties := map[string]any{
		"confidence":      map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}},
		"evidence_quotes": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	}
	required := []string{"value", "confidence", "evidence_quotes"}
	switch attribute {
	case detect.AttrBusinessModel:
		properties["value"] = nullableEnum(BusinessModels)
	case detect.AttrCompanyType:
		properties["value"] = nullableEnum(CompanyTypes)
	case detect.AttrIndustries:
		properties["value"] = enumList(Industries)
	case detect.AttrICPDepts:
		properties["value"] = enumList(Departments)
	case detect.AttrICPRegions:
		properties["value"] = enumList(Regions)
	case detect.AttrICPTitles:
		title := object(map[string]any{"title": map[string]any{"type": "string"}, "source": map[string]any{"type": "string"}}, []string{"title", "source"})
		properties["value"] = map[string]any{"type": "array", "items": title, "maxItems": maxICPTitles}
	default:
		properties["value"] = map[string]any{"type": "boolean"}
	}
	return object(properties, required)
}

func nullableEnum(values []string) map[string]any {
	options := make([]any, 0, len(values)+1)
	for _, value := range values {
		options = append(options, value)
	}
	return map[string]any{"type": []string{"string", "null"}, "enum": append(options, nil)}
}
