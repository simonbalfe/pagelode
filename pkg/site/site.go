package site

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/tech"
	"github.com/simonbalfe/pagelode/pkg/textmatch"
)

type Status string

const (
	StatusLive                Status = "live"
	StatusDead                Status = "dead"
	StatusParked              Status = "parked"
	StatusPlaceholder         Status = "placeholder"
	StatusBlocked             Status = "blocked"
	StatusRedirectedUnrelated Status = "redirected_unrelated"
)

type RedirectType string

const (
	RedirectNone           RedirectType = "none"
	RedirectSameSite       RedirectType = "same_site"
	RedirectSameDomainPath RedirectType = "same_domain_path"
	RedirectOtherDomain    RedirectType = "other_domain"
)

type Parked struct {
	Vendor   string   `json:"vendor,omitempty"`
	Evidence []string `json:"evidence"`
}

type Antibot struct {
	Vendor string `json:"vendor"`
}

type Evidence struct {
	Signal string `json:"signal"`
	Detail string `json:"detail"`
}

type Report struct {
	Input         string         `json:"input"`
	FinalURL      string         `json:"finalUrl,omitempty"`
	FinalDomain   string         `json:"finalDomain,omitempty"`
	Status        Status         `json:"status"`
	HTTPStatus    int            `json:"httpStatus,omitempty"`
	RedirectType  RedirectType   `json:"redirectType,omitempty"`
	RedirectChain []string       `json:"redirectChain,omitempty"`
	Parked        *Parked        `json:"parked,omitempty"`
	Placeholder   string         `json:"placeholder,omitempty"`
	Cloudflare    bool           `json:"cloudflare"`
	Antibot       *Antibot       `json:"antibot,omitempty"`
	JSRendering   *bool          `json:"jsRendering,omitempty"`
	Language      string         `json:"language,omitempty"`
	EnglishURL    string         `json:"englishUrl,omitempty"`
	NameServers   []string       `json:"nameServers,omitempty"`
	Addresses     []string       `json:"addresses,omitempty"`
	Tech          []tech.Finding `json:"tech,omitempty"`
	Evidence      []Evidence     `json:"evidence"`
}

type Options struct {
	Tech        bool
	English     bool
	NoRender    bool
	BlockAssets bool
}

type Checker struct {
	extractor *fetch.Service
}

func New(extractor *fetch.Service) *Checker {
	return &Checker{extractor: extractor}
}

type fetched struct {
	doc          fetch.Document
	err          string
	dns          *fetch.DNSRecord
	nxdomain     bool
	needsBrowser bool
}

func (f fetched) ok() bool {
	return f.doc.StatusCode != 0
}

type run struct {
	checker  *Checker
	options  Options
	host     string
	finalURL string
	report   Report
}

func (c *Checker) Check(ctx context.Context, input string, options Options) (Report, error) {
	ctx = fetch.WithBlockAssets(ctx, options.BlockAssets)
	host, start, err := normalizeInput(input)
	if err != nil {
		return Report{}, err
	}
	r := &run{checker: c, options: options, host: host, report: Report{Input: input}}
	if err := r.triage(ctx, start); err != nil {
		return Report{}, err
	}
	if r.report.Evidence == nil {
		r.report.Evidence = []Evidence{}
	}
	return r.report, nil
}

func normalizeInput(input string) (string, string, error) {
	value := strings.TrimSpace(input)
	if value == "" {
		return "", "", errors.New("check: provide a URL or domain")
	}
	start := ""
	if strings.Contains(value, "://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Hostname() == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
			return "", "", fmt.Errorf("check: invalid URL %q", input)
		}
		if strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" {
			start = value
		}
		return strings.TrimSuffix(strings.ToLower(parsed.Hostname()), "."), start, nil
	}
	if index := strings.IndexAny(value, "/?#"); index >= 0 {
		start = "https://" + value
		value = value[:index]
	}
	value = strings.TrimSuffix(strings.ToLower(value), ".")
	parsed, err := url.Parse("https://" + value)
	if err != nil || parsed.Hostname() == "" || strings.Contains(value, "@") {
		return "", "", fmt.Errorf("check: invalid domain %q", input)
	}
	return parsed.Hostname(), start, nil
}

func candidates(host, start string) []string {
	alternate := "www." + host
	if bare, ok := strings.CutPrefix(host, "www."); ok {
		alternate = bare
	}
	list := []string{"https://" + host, "https://" + alternate, "http://" + host}
	if start != "" {
		list = append([]string{start}, list...)
	}
	return list
}

func (r *run) evidence(signal, detail string) {
	r.report.Evidence = append(r.report.Evidence, Evidence{Signal: signal, Detail: detail})
}

func (r *run) plain(ctx context.Context, target string) fetched {
	result, err := r.checker.extractor.ExtractHTTP(ctx, target)
	if err != nil {
		return fetched{err: err.Error()}
	}
	out := fetched{dns: result.DNS, needsBrowser: result.Outcome == fetch.OutcomeNeedsBrowser}
	switch {
	case result.Plain != nil:
		out.doc = *result.Plain
	case result.Document.StatusCode != 0:
		out.doc = result.Document
	}
	for _, attempt := range result.Attempts {
		if attempt.Provider == fetch.ProviderDNS && attempt.Outcome == "dead" {
			out.nxdomain = true
		}
	}
	if !out.ok() {
		out.err = attemptError(result)
	}
	return out
}

func (r *run) rendered(ctx context.Context, target string) fetched {
	result, err := r.checker.extractor.ExtractBrowser(ctx, target)
	if err != nil {
		return fetched{err: err.Error()}
	}
	out := fetched{doc: result.Document, dns: result.DNS}
	if out.doc.StatusCode == 0 && out.doc.HTML == "" {
		out.doc = fetch.Document{}
		out.err = attemptError(result)
	} else if out.doc.StatusCode == 0 {
		out.doc.StatusCode = http.StatusOK
	}
	if out.doc.HTML != "" && out.doc.Type == "" {
		out.doc.Type = fetch.ContentHTML
	}
	if out.doc.FinalURL == "" && out.doc.HTML != "" {
		out.doc.FinalURL = target
	}
	return out
}

func attemptError(result fetch.Result) string {
	for i := len(result.Attempts) - 1; i >= 0; i-- {
		if detail := result.Attempts[i].Detail; detail != "" {
			return detail
		}
	}
	if result.Outcome != "" && result.Outcome != "ok" {
		return result.Outcome
	}
	return "no response"
}

func (r *run) triage(ctx context.Context, start string) error {
	var plain fetched
	target := ""
	var failures []string
	nxdomain := true
	for _, candidate := range candidates(r.host, start) {
		plain = r.plain(ctx, candidate)
		if ctx.Err() != nil {
			return fmt.Errorf("check %s: %w", r.host, ctx.Err())
		}
		r.recordDNS(plain.dns)
		if !plain.ok() && plain.needsBrowser && !r.options.NoRender {
			plain = r.rendered(ctx, candidate)
			if ctx.Err() != nil {
				return fmt.Errorf("check %s: %w", r.host, ctx.Err())
			}
		}
		if plain.ok() {
			target = candidate
			break
		}
		nxdomain = nxdomain && plain.nxdomain
		failures = append(failures, candidate+": "+plain.err)
	}
	if target == "" {
		r.report.Status = StatusDead
		if nxdomain {
			r.evidence("dns", "no DNS records for "+r.host)
		}
		r.evidence("live", "no response on any variant: "+strings.Join(failures, "; "))
		return nil
	}

	plainHTML := plain.doc.Type == fetch.ContentHTML || plain.doc.Type == ""
	plainPage := parse(plain.doc.HTML)
	plainChallenge := challenge(plain.doc, plainPage)
	mount, hasMount := emptyMount(plainPage.doc)
	noscript, hasNoscript := noscriptJS(plainPage.doc)
	deadStatus := plain.doc.StatusCode >= 400 && !plainChallenge.found
	var markers []string
	if plainPage.words < 300 {
		markers = append(markers, fmt.Sprintf("plain text %d words", plainPage.words))
	}
	if hasMount {
		markers = append(markers, "empty mount node "+mount)
	}
	if hasNoscript {
		markers = append(markers, "noscript warning \""+noscript+"\"")
	}
	if plainChallenge.found {
		markers = append(markers, "bot challenge: "+plainChallenge.detail)
	}
	needRender := plainHTML && !deadStatus && len(markers) > 0 && plain.doc.Provider != fetch.ProviderPatchright

	var rendered fetched
	renderedOK := false
	var renderedPage parsed
	var renderedChallenge challengeResult
	if needRender && !r.options.NoRender {
		rendered = r.rendered(ctx, target)
		if ctx.Err() != nil {
			return fmt.Errorf("check %s: %w", r.host, ctx.Err())
		}
		renderedOK = rendered.ok() && rendered.doc.HTML != ""
		if renderedOK {
			renderedPage = parse(rendered.doc.HTML)
			renderedChallenge = challenge(rendered.doc, renderedPage)
		}
	}

	final, finalPage, finalChallenge := plain, plainPage, plainChallenge
	if renderedOK && (!renderedChallenge.found || plainChallenge.found) {
		final, finalPage, finalChallenge = rendered, renderedPage, renderedChallenge
	}

	finalURL := final.doc.FinalURL
	if finalURL == "" {
		finalURL = target
	}
	r.finalURL = finalURL
	r.report.FinalURL = finalURL
	r.report.FinalDomain = strings.TrimPrefix(hostname(finalURL), "www.")
	r.report.HTTPStatus = final.doc.StatusCode
	r.report.RedirectChain = plain.doc.RedirectChain
	r.report.RedirectType = redirectType(r.host, finalURL)
	r.evidence("redirect", fmt.Sprintf("requested %s, final %s (%s)", r.host, finalURL, r.report.RedirectType))

	r.jsRendering(plainPage, renderedPage, renderedOK, needRender, plainHTML, deadStatus, plainChallenge, renderedChallenge, markers)
	r.antibot(plain, rendered, renderedOK, plainChallenge, renderedChallenge, finalChallenge)
	r.cloudflare(plain, rendered, renderedOK)
	parked := r.parked(plain, rendered, renderedOK, finalPage, final.doc)
	if r.options.Tech {
		var renderedDoc *fetch.Document
		if renderedOK {
			renderedDoc = &rendered.doc
		}
		r.report.Tech = detectTech(plain.doc, renderedDoc)
	}
	r.report.Language = detectLanguage(finalPage)

	state, stateDetail := "", ""
	if !finalChallenge.found && !parked {
		state, stateDetail = placeholderState(finalPage)
	}
	r.report.Placeholder = state

	switch {
	case finalChallenge.found:
		r.report.Status = StatusBlocked
		r.evidence("live", "state=blocked: "+finalChallenge.state+" "+finalChallenge.detail)
		return nil
	case parked:
		r.report.Status = StatusParked
		return nil
	case linkInBioHost(finalURL):
		r.report.Status = StatusRedirectedUnrelated
		r.evidence("live", "state=redirected_unrelated: link-in-bio page, not a company site")
		return nil
	case r.report.RedirectType == RedirectOtherDomain:
		related, reason := relatedRedirect(r.host, finalURL, finalPage)
		if !related {
			r.report.Status = StatusRedirectedUnrelated
			r.evidence("live", "state=redirected_unrelated: "+reason)
			return nil
		}
		r.evidence("redirect", "related: "+reason)
	}

	status := StatusLive
	detail := fmt.Sprintf("HTTP %d, %d words", final.doc.StatusCode, finalPage.words)
	switch {
	case state != "":
		status = StatusPlaceholder
		detail = "state=" + state + ": " + stateDetail
	case final.doc.StatusCode < 200 || final.doc.StatusCode >= 300:
		status = StatusDead
		detail = fmt.Sprintf("state=error: final HTTP %d without a bot challenge", final.doc.StatusCode)
	case !plainHTML && !renderedOK:
		status = StatusDead
		detail = fmt.Sprintf("state=error: non-HTML home page (%s)", plain.doc.Type)
	case finalPage.words < 50:
		status = StatusDead
		detail = fmt.Sprintf("state=error: rendered text %d words (< 50)", finalPage.words)
	}
	r.report.Status = status
	r.evidence("live", detail)
	if status == StatusLive && r.options.English {
		r.english(ctx, finalPage)
	}
	return nil
}

func (r *run) recordDNS(record *fetch.DNSRecord) {
	if record == nil || len(r.report.Addresses) > 0 {
		return
	}
	r.report.Addresses = record.Addresses
	r.report.NameServers = record.NameServers
}

func redirectType(inputHost, finalURL string) RedirectType {
	parsed, err := url.Parse(finalURL)
	if err != nil {
		return RedirectNone
	}
	finalHost := strings.ToLower(parsed.Hostname())
	if registeredDomain(finalHost) != registeredDomain(inputHost) {
		return RedirectOtherDomain
	}
	path := strings.Trim(parsed.Path, "/")
	if strings.TrimPrefix(finalHost, "www.") != strings.TrimPrefix(inputHost, "www.") || path != "" {
		return RedirectSameDomainPath
	}
	if finalHost == inputHost && parsed.Scheme == "https" {
		return RedirectNone
	}
	return RedirectSameSite
}

func (r *run) jsRendering(plainPage, renderedPage parsed, renderedOK, needRender, plainHTML, deadStatus bool, plainChallenge, renderedChallenge challengeResult, markers []string) {
	switch {
	case !plainHTML || deadStatus:
		return
	case !needRender:
		r.report.JSRendering = new(false)
		r.evidence("js_rendering", fmt.Sprintf("plain fetch %d words, no empty mount node, noscript warning or challenge", plainPage.words))
		return
	case r.options.NoRender:
		r.evidence("js_rendering", "render skipped; markers: "+strings.Join(markers, ", "))
		return
	case !renderedOK || plainChallenge.found || renderedChallenge.found:
		return
	}
	plainWords, renderedWords := plainPage.words, renderedPage.words
	value := float64(plainWords) < 0.3*float64(renderedWords) || plainWords < 100 && renderedWords > 300
	detail := fmt.Sprintf("plain %d words vs rendered %d words", plainWords, renderedWords)
	if len(markers) > 0 {
		detail += "; markers: " + strings.Join(markers, ", ")
	}
	r.report.JSRendering = new(value)
	r.evidence("js_rendering", detail)
}

func (r *run) antibot(plain, rendered fetched, renderedOK bool, plainChallenge, renderedChallenge, finalChallenge challengeResult) {
	_, signals, _ := protection(plain.doc)
	if renderedOK {
		_, more, _ := protection(rendered.doc)
		signals = append(signals, more...)
	}
	vendor := ""
	var details []string
	for _, result := range []challengeResult{finalChallenge, plainChallenge, renderedChallenge} {
		if result.found {
			if vendor == "" {
				vendor = result.vendor
			}
			details = appendUnique(details, "state="+result.state+": "+result.detail)
		}
	}
	for _, candidate := range signals {
		if vendor == "" {
			vendor = candidate.vendor
		}
		details = appendUnique(details, candidate.vendor+" "+candidate.detail)
	}
	if len(details) == 0 {
		return
	}
	if vendor == "" {
		vendor = "unknown"
	}
	r.report.Antibot = &Antibot{Vendor: vendor}
	for _, detail := range details[:min(len(details), 5)] {
		r.evidence("antibot", detail)
	}
}

func (r *run) cloudflare(plain, rendered fetched, renderedOK bool) {
	var details []string
	for _, server := range r.report.NameServers {
		if strings.HasSuffix(strings.TrimSuffix(strings.ToLower(server), "."), "ns.cloudflare.com") {
			details = appendUnique(details, "NS "+server)
		}
	}
	docs := []fetch.Document{plain.doc}
	if renderedOK {
		docs = append(docs, rendered.doc)
	}
	for _, doc := range docs {
		signals, _, _ := protection(doc)
		for _, candidate := range signals {
			details = appendUnique(details, candidate.detail)
		}
	}
	if len(details) == 0 {
		for _, doc := range docs {
			if index := strings.Index(doc.HTML, "/cdn-cgi/"); index >= 0 {
				details = append(details, "html "+excerpt(doc.HTML, index, 80))
				break
			}
		}
	}
	if len(details) == 0 {
		return
	}
	r.report.Cloudflare = true
	for _, detail := range details {
		r.evidence("cloudflare", detail)
	}
}

func (r *run) parked(plain, rendered fetched, renderedOK bool, page parsed, final fetch.Document) bool {
	vendor := ""
	var details []string
	urls := append(append([]string{}, plain.doc.RedirectChain...), plain.doc.FinalURL)
	if renderedOK {
		urls = append(urls, rendered.doc.FinalURL)
	}
	for _, raw := range urls {
		if found, ok := parkingHost(raw); ok {
			if vendor == "" {
				vendor = found
			}
			details = appendUnique(details, "redirected to parking host "+hostname(raw))
		}
	}
	if found, server, ok := parkedNameServer(r.report.NameServers); ok {
		if vendor == "" {
			vendor = found
		}
		details = appendUnique(details, "NS "+server)
	}
	text := strings.ToLower(page.text) + " " + strings.ToLower(page.title)
	for rest := text; ; {
		bounds := parkingText.FindStringIndex(rest, textmatch.Fold(rest))
		if bounds == nil {
			break
		}
		match := rest[bounds[0]:bounds[1]]
		if slices.Contains(strongParkingText, match) || page.words < 1000 {
			details = appendUnique(details, "text \""+match+"\"")
		}
		rest = rest[bounds[1]:]
	}
	if len(details) == 0 {
		return false
	}
	if vendor == "" {
		vendor = parkedVendorInHTML(lowerHTML(final.HTML))
	}
	r.report.Parked = &Parked{Vendor: vendor, Evidence: details}
	for _, detail := range details {
		r.evidence("parked", detail)
	}
	return true
}

func Technologies(result fetch.Result) []tech.Finding {
	if result.Plain == nil || result.Plain.StatusCode == 0 || result.Plain.HTML == result.Document.HTML {
		return detectTech(result.Document, nil)
	}
	return detectTech(*result.Plain, &result.Document)
}

func detectTech(plain fetch.Document, rendered *fetch.Document) []tech.Finding {
	input := techInput(plain)
	if rendered != nil {
		more := techInput(*rendered)
		input.HTML = more.HTML
		headers := make(map[string]string, len(input.Headers)+len(more.Headers))
		for name, value := range more.Headers {
			headers[name] = value
		}
		for name, value := range input.Headers {
			headers[name] = value
		}
		input.Headers = headers
		input.Cookies = append(input.Cookies, more.Cookies...)
		if input.URL == "" {
			input.URL = more.URL
		}
	}
	findings := tech.Detect(input)
	if findings == nil {
		return []tech.Finding{}
	}
	return findings
}

func (r *run) english(ctx context.Context, home parsed) {
	if r.report.Language == "" || strings.HasPrefix(r.report.Language, "en") {
		return
	}
	homeNormalized, _ := normalize(r.finalURL, "")
	for _, target := range englishCandidates(home, r.finalURL) {
		if normalized, ok := normalize(target, ""); ok && normalized == homeNormalized {
			continue
		}
		page := r.plain(ctx, target)
		if ctx.Err() != nil {
			return
		}
		candidate := parse(page.doc.HTML)
		if page.ok() && candidate.words < 100 && !r.options.NoRender {
			if rendered := r.rendered(ctx, target); rendered.ok() && rendered.doc.HTML != "" {
				renderedCandidate := parse(rendered.doc.HTML)
				if !challenge(rendered.doc, renderedCandidate).found {
					page, candidate = rendered, renderedCandidate
				}
			}
			if ctx.Err() != nil {
				return
			}
		}
		if !page.ok() || page.doc.StatusCode != http.StatusOK || softNotFound(candidate) || candidate.text == "" || strings.EqualFold(candidate.text, home.text) || !strings.HasPrefix(detectLanguage(candidate), "en") {
			continue
		}
		r.report.EnglishURL = page.doc.FinalURL
		if r.report.EnglishURL == "" {
			r.report.EnglishURL = target
		}
		r.evidence("english", "English version at "+r.report.EnglishURL)
		return
	}
	r.evidence("english", "no English version found")
}

func appendUnique(list []string, value string) []string {
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func excerpt(text string, index, radius int) string {
	start, end := max(index-radius, 0), min(index+radius, len(text))
	return strings.ToValidUTF8(collapse(text[start:end]), "")
}
