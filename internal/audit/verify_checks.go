package audit

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/llm"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	levelPass = "pass"
	levelWarn = "warn"
	levelFail = "fail"

	checkEvidencePresent = "evidence_present"
	checkRuleName        = "rule_name"
	checkMatchedPresent  = "matched_present"
	checkMatchedInSource = "matched_in_source"
	checkLocatable       = "proof_locatable"
	checkConfidence      = "confidence_method"
	checkNullReason      = "null_reason"
	checkType            = "value_type"
	checkFormat          = "value_format"
	checkInvariant       = "cross_signal"
	checkStable          = "deterministic"
)

var (
	rulePattern  = regexp.MustCompile(`^[a-z0-9_]+\.[a-z0-9_.]+$`)
	phonePattern = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)
	datePattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	langPattern  = regexp.MustCompile(`^[a-z]{2,3}$`)
	domainRegexp = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

	knownMethods     = []model.Method{model.MethodCode, model.MethodLink, model.MethodText, model.MethodLLM, model.MethodExternal, model.MethodDerived}
	knownConfidences = []model.Confidence{model.ConfidenceLow, model.ConfidenceMedium, model.ConfidenceHigh}

	allowedValues = map[string][]string{
		"ad_pixels":        {"google_ads", "meta", "linkedin"},
		"support_channels": {"phone", "email", "chat", "ticket"},
		"website_gaps":     {"no_booking", "no_chat", "no_contact_form", "no_mobile_viewport", "no_https"},
		"dmarc_policy":     {"missing", "none", "quarantine", "reject", "invalid"},
		"business_model":   llm.BusinessModels,
		"company_type":     llm.CompanyTypes,
		"icp_departments":  llm.Departments,
		"icp_regions":      llm.Regions,
	}
	maxListItems = map[string]int{"integration_names": 200}
)

type violation struct {
	check     string
	attribute string
	rule      string
	detail    string
	hard      bool
}

type ruleObservation struct {
	attribute string
	rule      string
	verified  bool
	skipped   bool
}

type siteReport struct {
	violations   []violation
	observations []ruleObservation
	populated    map[string]bool
	nulls        map[string]bool
}

func (r *siteReport) fail(check string, attribute string, rule string, hard bool, format string, args ...any) {
	r.violations = append(r.violations, violation{check: check, attribute: attribute, rule: rule, hard: hard, detail: fmt.Sprintf(format, args...)})
}

func checkSite(snapshot model.Snapshot, result detect.Result) siteReport {
	report := siteReport{populated: map[string]bool{}, nulls: map[string]bool{}}
	evidence := map[string]model.Evidence{}
	for _, item := range result.Evidence {
		evidence[item.Attribute] = item
	}
	index := &sourceIndex{snapshot: snapshot}
	for _, attribute := range detect.Attributes {
		value := result.Row[attribute.Name]
		item, hasEvidence := evidence[attribute.Name]
		report.checkNull(attribute, value, item, hasEvidence)
		if value == nil {
			report.nulls[attribute.Name] = true
			continue
		}
		report.checkValue(attribute, value)
		if !populated(value) {
			continue
		}
		report.populated[attribute.Name] = true
		report.checkEvidence(attribute.Name, item, hasEvidence, index)
	}
	report.checkInvariants(result.Row)
	return report
}

func (r *siteReport) checkNull(attribute detect.Attribute, value any, item model.Evidence, hasEvidence bool) {
	switch {
	case value == nil && hasEvidence && item.NullReason == "":
		r.fail(checkNullReason, attribute.Name, "", true, "value is null and the evidence row has no null_reason")
	case value == nil && !hasEvidence && (attribute.Kind == detect.Bool || attribute.Kind == detect.List):
		r.fail(checkNullReason, attribute.Name, "", true, "yes/no or list value is null and has no evidence row")
	case value != nil && hasEvidence && item.NullReason != "":
		r.fail(checkNullReason, attribute.Name, "", true, "value is set but evidence says null: %s", item.NullReason)
	}
}

func (r *siteReport) checkValue(attribute detect.Attribute, value any) {
	if problem := typeProblem(attribute.Kind, value); problem != "" {
		r.fail(checkType, attribute.Name, "", true, "%s: %v", problem, value)
		return
	}
	for _, problem := range formatProblems(attribute.Name, value) {
		r.fail(checkFormat, attribute.Name, "", true, "%s", problem)
	}
}

func (r *siteReport) checkEvidence(name string, item model.Evidence, hasEvidence bool, index *sourceIndex) {
	if !hasEvidence || len(item.Evidence) == 0 {
		r.fail(checkEvidencePresent, name, "", true, "value is set but has no evidence")
		return
	}
	if !slices.Contains(knownConfidences, item.Confidence) || !slices.Contains(knownMethods, item.Method) {
		r.fail(checkConfidence, name, "", true, "confidence %q method %q", item.Confidence, item.Method)
	}
	for _, proof := range item.Evidence {
		r.checkProof(name, item, proof, index)
	}
}

func (r *siteReport) checkProof(name string, item model.Evidence, proof model.Proof, index *sourceIndex) {
	rule := proof.Rule
	if !rulePattern.MatchString(rule) {
		r.fail(checkRuleName, name, rule, true, "rule %q is not <topic>.<rule>", rule)
		rule = name + ".unnamed"
	}
	if proof.URL == "" && proof.Snippet == "" && proof.SourceURL == "" {
		r.fail(checkLocatable, name, rule, true, "proof has no url, source url or snippet")
	}
	observation := ruleObservation{attribute: name, rule: rule}
	switch index.verify(rule, proof, item.Method) {
	case verdictVerified:
		observation.verified = true
	case verdictSkipped:
		observation.skipped = true
	case verdictMissingTrigger:
		observation.skipped = true
		r.fail(checkMatchedPresent, name, rule, true, "proof has no matched trigger (snippet: %s)", shorten(proof.Snippet, 80))
	default:
		r.fail(checkMatchedInSource, name, rule, true, "matched %q is nowhere in the crawled pages (url: %s)", shorten(proof.Matched, 70), shorten(proof.URL, 60))
	}
	r.observations = append(r.observations, observation)
}

type sourceIndex struct {
	snapshot       model.Snapshot
	text           string
	squashed       string
	squashedDec    string
	decoded        string
	digits         string
	docs           []*goquery.Document
	built          bool
	squashBuilt    bool
	squashDecBuilt bool
	decodedBuilt   bool
	digitsBuilt    bool
	docsBuilt      bool
}

func sourceCorpus(snapshot model.Snapshot) string {
	var builder strings.Builder
	add := func(values ...string) {
		for _, value := range values {
			builder.WriteString(value)
			builder.WriteByte('\n')
		}
	}
	site := snapshot.Site
	add(site.Website, site.FinalURL, site.FinalDomain, site.ParkedVendor, site.AntibotVendor, site.SiteLanguage, snapshot.RSS)
	add(site.NameServers...)
	if site.MailDNS != nil {
		add(site.MailDNS.Domain)
		add(site.MailDNS.MX...)
		add(site.MailDNS.TXT...)
		add(site.MailDNS.DMARC...)
	}
	for _, check := range site.AdLibraries {
		add(check.Query, check.URL)
		for _, ad := range check.Ads {
			add(ad.ID, ad.PageName, ad.LinkURL, ad.URL)
		}
	}
	for _, page := range snapshot.Pages {
		add(page.RequestedURL, page.FinalURL, page.Title, page.MetaDescription, page.Markdown, page.HTML, page.RawHTML)
		add(page.Cookies...)
		add(page.ScriptHosts...)
		for key, value := range page.ResponseHeaders {
			add(key + ": " + value)
		}
		for _, variant := range page.Variants {
			add(variant.HTML)
		}
	}
	for _, link := range snapshot.Links {
		add(link.HrefRaw, link.URLNormalized, link.LinkDomain, link.AnchorText, link.SourceURL)
		if link.Lastmod != nil {
			add(link.Lastmod.UTC().Format(time.RFC3339), link.Lastmod.UTC().Format("2006-01-02"))
		}
	}
	return builder.String()
}

func normalizeSource(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}

func squash(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))
	for _, char := range text {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

func typeProblem(kind detect.Kind, value any) string {
	switch kind {
	case detect.Bool:
		if _, ok := value.(bool); !ok {
			return "not a boolean"
		}
	case detect.List:
		if _, ok := value.([]string); !ok {
			return "not a string list"
		}
	case detect.Text:
		if _, ok := value.(string); !ok {
			return "not text"
		}
	case detect.Int:
		if _, ok := value.(int); !ok {
			return "not an integer"
		}
	case detect.Number:
		if _, ok := value.(float64); !ok {
			return "not a number"
		}
	}
	return ""
}

func populated(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case []string:
		return len(typed) > 0
	case string:
		return typed != ""
	case nil:
		return false
	}
	return true
}

func formatProblems(name string, value any) []string {
	var problems []string
	switch typed := value.(type) {
	case string:
		problems = textProblems(name, typed)
	case []string:
		problems = listProblems(name, typed)
	case int:
		if typed < 1 || typed > 2000 {
			problems = append(problems, fmt.Sprintf("count %d is outside 1 to 2000", typed))
		}
	case float64:
		if typed <= 0 || typed > 1_000_000 {
			problems = append(problems, fmt.Sprintf("price %v is outside 0 to 1,000,000", typed))
		}
	}
	return problems
}

func textProblems(name string, value string) []string {
	var problems []string
	if value != strings.TrimSpace(value) {
		problems = append(problems, fmt.Sprintf("%q has surrounding whitespace", value))
	}
	switch name {
	case "hq_phone":
		if !phonePattern.MatchString(value) {
			problems = append(problems, fmt.Sprintf("%q is not E.164", value))
		}
	case "blog_last_post_date", "last_website_update":
		problems = append(problems, dateProblems(value)...)
	case "final_domain":
		if !domainRegexp.MatchString(value) || strings.HasPrefix(value, "www.") {
			problems = append(problems, fmt.Sprintf("%q is not a bare lowercase domain", value))
		}
	case "dmarc_policy", "business_model":
		if !slices.Contains(allowedValues[name], value) {
			problems = append(problems, fmt.Sprintf("%q is not one of %s", value, strings.Join(allowedValues[name], ", ")))
		}
	}
	return problems
}

func dateProblems(value string) []string {
	if !datePattern.MatchString(value) {
		return []string{fmt.Sprintf("%q is not YYYY-MM-DD", value)}
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return []string{fmt.Sprintf("%q is not a real date", value)}
	}
	if parsed.Year() < 1995 || parsed.After(time.Now().AddDate(0, 0, 1)) {
		return []string{fmt.Sprintf("%s is before 1995 or in the future", value)}
	}
	return nil
}

func listProblems(name string, values []string) []string {
	var problems []string
	seen := map[string]bool{}
	for _, value := range values {
		switch {
		case strings.TrimSpace(value) == "":
			problems = append(problems, "list has an empty item")
		case seen[value]:
			problems = append(problems, fmt.Sprintf("list repeats %q", value))
		case utf8.RuneCountInString(value) > 120:
			problems = append(problems, fmt.Sprintf("item %q is over 120 characters", shorten(value, 40)))
		}
		seen[value] = true
		if allowed, restricted := allowedValues[name]; restricted && !slices.Contains(allowed, value) {
			problems = append(problems, fmt.Sprintf("%q is not one of %s", value, strings.Join(allowed, ", ")))
		}
		if name == "site_languages" && !langPattern.MatchString(value) {
			problems = append(problems, fmt.Sprintf("%q is not a language code", value))
		}
	}
	limit, limited := maxListItems[name]
	if !limited {
		limit = 60
	}
	if len(values) > limit {
		problems = append(problems, fmt.Sprintf("%d items, over the %d limit", len(values), limit))
	}
	return problems
}

func (r *siteReport) checkInvariants(row map[string]any) {
	flag := func(name string) bool {
		value, _ := row[name].(bool)
		return value
	}
	list := func(name string) []string {
		value, _ := row[name].([]string)
		return value
	}
	text := func(name string) string {
		value, _ := row[name].(string)
		return value
	}
	if flag("is_ai_native") && !flag("is_ai_enabled") {
		r.fail(checkInvariant, "is_ai_enabled", "", true, "is_ai_native is true but is_ai_enabled is not")
	}
	if flag("is_live") && flag("is_parked_domain") {
		r.fail(checkInvariant, "is_parked_domain", "", true, "site is both live and parked")
	}
	if flag("is_live") && text("final_domain") == "" {
		r.fail(checkInvariant, "final_domain", "", true, "site is live but has no final_domain")
	}
	gaps := list("website_gaps")
	if flag("has_chat") && slices.Contains(gaps, "no_chat") {
		r.fail(checkInvariant, "website_gaps", "", true, "no_chat is listed but has_chat is true")
	}
	if flag("has_booking_calendar") && slices.Contains(gaps, "no_booking") {
		r.fail(checkInvariant, "website_gaps", "", true, "no_booking is listed but has_booking_calendar is true")
	}
	if len(gaps) > 0 && !flag("has_chat") && !slices.Contains(gaps, "no_chat") {
		r.fail(checkInvariant, "website_gaps", "", true, "has_chat is false but no_chat is missing")
	}
	if len(gaps) > 0 && !flag("has_booking_calendar") && !slices.Contains(gaps, "no_booking") {
		r.fail(checkInvariant, "website_gaps", "", true, "has_booking_calendar is false but no_booking is missing")
	}
	if slices.Contains(list("support_channels"), "chat") && !flag("has_chat") {
		r.fail(checkInvariant, "support_channels", "", true, "chat is listed but has_chat is false")
	}
	lowest, hasLowest := row["lowest_price_amount"].(float64)
	highest, hasHighest := row["highest_price_amount"].(float64)
	if hasLowest && hasHighest && lowest > highest {
		r.fail(checkInvariant, "highest_price_amount", "", true, "lowest price %v is above highest price %v", lowest, highest)
	}
	gateway := text("email_security_gateway")
	if gateway != "" && gateway != "none" && text("email_provider") == "none" {
		r.fail(checkInvariant, "email_security_gateway", "", true, "gateway %s but the provider says there is no MX", gateway)
	}
	if updated, posted := text("last_website_update"), text("blog_last_post_date"); updated != "" && posted != "" && updated < posted {
		r.fail(checkInvariant, "last_website_update", "", false, "last update %s is older than newest blog post %s", updated, posted)
	}
	if text("ats_vendor") != "" && !flag("has_careers_page") {
		r.fail(checkInvariant, "ats_vendor", "", false, "ATS vendor %s but has_careers_page is false", text("ats_vendor"))
	}
	if flag("is_shopify") && flag("is_woocommerce") {
		r.fail(checkInvariant, "is_woocommerce", "", false, "both is_shopify and is_woocommerce are true")
	}
}
