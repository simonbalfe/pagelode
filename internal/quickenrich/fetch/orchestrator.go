package fetch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultMaxCharacters  = 12_000
	thinContentCharacters = 500
	thinContentScripts    = 3
)

type Options struct {
	MaxCharacters int
	Mode          Mode
}

func DefaultOptions() Options {
	return Options{MaxCharacters: DefaultMaxCharacters, Mode: ModeAuto}
}

const OutcomeNeedsBrowser = "needs_browser"

type Fetcher interface {
	Fetch(context.Context, string, Session) (Document, error)
}

type Attempt struct {
	Provider       Provider `json:"provider"`
	Outcome        string   `json:"outcome"`
	Status         int      `json:"status,omitempty"`
	DurationMS     int64    `json:"durationMs"`
	Detail         string   `json:"detail,omitempty"`
	Classification string   `json:"classification,omitempty"`
	RenderScore    int      `json:"renderScore,omitempty"`
	AntiBot        string   `json:"antiBot,omitempty"`
}

type ChallengeSolver interface {
	Solves(vendor string) bool
}

type ProxyFallback interface {
	Escalate(host string) bool
}

type Result struct {
	URL         string      `json:"url"`
	FinalURL    string      `json:"finalUrl,omitempty"`
	Title       string      `json:"title,omitempty"`
	Content     string      `json:"content"`
	ContentType ContentType `json:"contentType"`
	Provider    Provider    `json:"provider"`
	Outcome     string      `json:"outcome"`
	Links       []string    `json:"links"`
	Attempts    []Attempt   `json:"attempts"`
	DNS         *DNSRecord  `json:"dns,omitempty"`
	Document    Document    `json:"-"`
	Plain       *Document   `json:"-"`
}

type Service struct {
	http       Fetcher
	lightpanda Fetcher
	browser    Fetcher
	capsolver  Fetcher
	routes     *Routes
	clearances *Clearances
	resolver   *Resolver
	proxy      ProxyFallback
}

func NewService(httpFetcher Fetcher, lightpandaFetcher Fetcher, browserFetcher Fetcher, capSolverFetcher Fetcher, routes *Routes, clearances *Clearances) *Service {
	return &Service{
		http:       httpFetcher,
		lightpanda: lightpandaFetcher,
		browser:    browserFetcher,
		capsolver:  capSolverFetcher,
		routes:     routes,
		clearances: clearances,
	}
}

func (s *Service) WithResolver(resolver *Resolver) *Service {
	s.resolver = resolver
	return s
}

func (s *Service) WithProxyFallback(proxy ProxyFallback) *Service {
	s.proxy = proxy
	return s
}

func (s *Service) checkDNS(ctx context.Context, state *runState) (Result, bool) {
	if s.resolver == nil || state.dns != nil {
		return Result{}, false
	}
	started := time.Now()
	record, err := s.resolver.Check(ctx, state.host)
	duration := time.Since(started).Milliseconds()
	if errors.Is(err, ErrHostNotFound) {
		state.attempts = append(state.attempts, Attempt{Provider: ProviderDNS, Outcome: "dead", DurationMS: duration, Detail: "host has no DNS records"})
		return failedResult(*state, Document{Provider: ProviderDNS, Type: ContentUnknown}, "dead"), true
	}
	if err != nil {
		state.attempts = append(state.attempts, Attempt{Provider: ProviderDNS, Outcome: "error", DurationMS: duration, Detail: concise(err)})
		return Result{}, false
	}
	state.dns = &record
	return Result{}, false
}

func (s *Service) ExtractHTTP(ctx context.Context, input string) (Result, error) {
	return s.extract(ctx, input, s.httpOnly)
}

func (s *Service) ExtractBrowser(ctx context.Context, input string) (Result, error) {
	return s.extract(ctx, input, s.browserStages)
}

func (s *Service) extract(ctx context.Context, input string, run func(context.Context, *runState) (Result, error)) (Result, error) {
	state, err := newRunState(input, DefaultOptions())
	if err != nil {
		return Result{}, err
	}
	result, err := run(ctx, &state)
	if err != nil || !s.retryThroughProxy(state, result) {
		return result, err
	}
	retry, err := newRunState(input, DefaultOptions())
	if err != nil {
		return result, nil
	}
	retry.dns = state.dns
	retry.plain = state.plain
	retry.attempts = state.attempts
	retry.markLastAttempt(retry.attempts[len(retry.attempts)-1].Outcome, retry.attempts[len(retry.attempts)-1].Detail+"; retrying through the proxy")
	return run(ctx, &retry)
}

func (s *Service) retryThroughProxy(state runState, result Result) bool {
	if s.proxy == nil || !state.blocked || result.Outcome == "ok" || result.Outcome == "dead" || len(state.attempts) == 0 {
		return false
	}
	return s.proxy.Escalate(state.host)
}

func (s *Service) httpOnly(ctx context.Context, state *runState) (Result, error) {
	if result, done := s.checkDNS(ctx, state); done {
		return result, nil
	}
	result, _, done, err := s.httpStage(ctx, state)
	if done || err != nil {
		return result, err
	}
	if state.provisional != nil && !state.provisional.thin {
		return provisionalResult(*state), nil
	}
	return needsBrowserResult(*state), nil
}

func (s *Service) browserStages(ctx context.Context, state *runState) (Result, error) {
	if result, done := s.checkDNS(ctx, state); done {
		return result, nil
	}
	state.deferOnCapacity = true
	state.lightweight = !s.routedToPatchright(state.host)
	if result, done := s.tryLightpanda(ctx, state, Session{}); done {
		return result, nil
	}
	if result, done := s.trySolverFirst(ctx, state, Session{}); done {
		return result, nil
	}
	return s.tryPatchright(ctx, state, Session{})
}

func (s *Service) routedToPatchright(host string) bool {
	preferred, ok := s.routes.Preferred(host)
	return ok && preferred == ProviderPatchright && s.browser != nil
}

func (s *Service) httpStage(ctx context.Context, state *runState) (Result, Session, bool, error) {
	if result, done := s.tryReplay(ctx, state); done {
		return result, Session{}, true, nil
	}
	if s.routedToPatchright(state.host) {
		return Result{}, Session{}, false, nil
	}

	document, classification, ok := s.attempt(ctx, state, ProviderTLS, s.http, Session{})
	if !ok {
		if state.certificateRejected {
			return failedResult(*state, state.last, "failed"), Session{}, true, nil
		}
		return Result{}, Session{}, false, nil
	}
	if result, done := s.resolveDocument(state, document, classification); done {
		return result, Session{}, true, nil
	}

	switch classification.Kind {
	case Dead:
		return failedResult(*state, document, "dead"), Session{}, true, nil
	case Accept:
		if document.Type != ContentHTML {
			return failedResult(*state, document, "failed"), Session{}, true, nil
		}
		state.lightweight = true
		return Result{}, document.Session, false, nil
	case NeedsRender:
		state.lightweight = true
		return Result{}, document.Session, false, nil
	case Blocked, Retryable:
		return Result{}, document.Session, false, nil
	default:
		return Result{}, Session{}, true, fmt.Errorf("extract: unsupported classification %q", classification.Kind)
	}
}

func (s *Service) tryReplay(ctx context.Context, state *runState) (Result, bool) {
	session, ok := s.clearances.Get(state.host)
	if !ok {
		return Result{}, false
	}
	document, classification, ok := s.attempt(ctx, state, ProviderReplay, s.http, session)
	if ok {
		if result, done := s.resolveDocument(state, document, classification); done {
			return result, true
		}
		if classification.Kind == Dead {
			return failedResult(*state, document, "dead"), true
		}
	}
	s.clearances.Forget(state.host)
	return Result{}, false
}

func (s *Service) tryLightpanda(ctx context.Context, state *runState, session Session) (Result, bool) {
	if s.lightpanda == nil || !state.lightweight {
		return Result{}, false
	}
	document, classification, ok := s.attempt(ctx, state, ProviderLightpanda, s.lightpanda, session)
	if !ok {
		return Result{}, false
	}
	if classification.Kind == Dead {
		return failedResult(*state, document, "dead"), true
	}
	return s.resolveDocument(state, document, classification)
}

func (s *Service) tryPatchright(ctx context.Context, state *runState, session Session) (Result, error) {
	if s.browser == nil || state.tried[ProviderPatchright] {
		return s.tryCapSolver(ctx, state, session)
	}
	document, classification, ok := s.attempt(ctx, state, ProviderPatchright, s.browser, session)
	if !ok {
		if state.capacityErr != nil {
			return Result{}, state.capacityErr
		}
		return s.tryCapSolver(ctx, state, session)
	}
	if result, done := s.resolveDocument(state, document, classification); done {
		if result.Provider == ProviderPatchright {
			s.routes.Record(state.host, ProviderPatchright)
			s.clearances.Record(state.host, document.Session)
		}
		return result, nil
	}
	if classification.Kind == Dead {
		return failedResult(*state, document, "dead"), nil
	}
	return s.tryCapSolver(ctx, state, document.Session)
}

func (s *Service) trySolverFirst(ctx context.Context, state *runState, session Session) (Result, bool) {
	if state.vendor != VendorDataDome || !s.solves(state.vendor) {
		return Result{}, false
	}
	document, classification, ok := s.attempt(ctx, state, ProviderCapSolver, s.capsolver, session)
	if !ok {
		return Result{}, false
	}
	if result, done := s.resolveDocument(state, document, classification); done {
		return result, true
	}
	if classification.Kind == Dead {
		return failedResult(*state, document, "dead"), true
	}
	return Result{}, false
}

func (s *Service) solves(vendor string) bool {
	if s.capsolver == nil {
		return false
	}
	solver, ok := s.capsolver.(ChallengeSolver)
	return !ok || solver.Solves(vendor)
}

func (s *Service) tryCapSolver(ctx context.Context, state *runState, session Session) (Result, error) {
	if s.capsolver == nil || state.tried[ProviderCapSolver] || state.vendor != "" && !s.solves(state.vendor) {
		return failedResult(*state, state.last, "failed"), nil
	}
	document, classification, ok := s.attempt(ctx, state, ProviderCapSolver, s.capsolver, session)
	if !ok {
		return failedResult(*state, state.last, "failed"), nil
	}
	if result, done := s.resolveDocument(state, document, classification); done {
		return result, nil
	}
	if classification.Kind == Dead {
		return failedResult(*state, document, "dead"), nil
	}
	return failedResult(*state, document, "failed"), nil
}

func provisionalResult(state runState) Result {
	held := state.provisional
	return successResult(state, held.document, bounded(held.content, state.maxCharacters), held.links, held.title)
}

func (s *Service) attempt(ctx context.Context, state *runState, provider Provider, fetcher Fetcher, session Session) (Document, Verdict, bool) {
	state.tried[provider] = true
	started := time.Now()
	document, err := fetcher.Fetch(ctx, state.target, session)
	duration := time.Since(started).Milliseconds()
	if err != nil {
		state.attempts = append(state.attempts, Attempt{Provider: provider, Outcome: "error", DurationMS: duration, Detail: concise(err)})
		state.last = Document{Provider: provider, Type: ContentUnknown}
		if state.deferOnCapacity && provider == ProviderPatchright && (errors.Is(err, ErrSaturated) || errors.Is(err, ErrUnavailable)) {
			state.capacityErr = fmt.Errorf("extract: browser capacity: %w", err)
		}
		if provider == ProviderTLS && certificateRejected(err) {
			state.certificateRejected = true
		}
		return Document{}, Verdict{}, false
	}

	document.Provider = provider
	classification := Classify(document)
	document.Verdict = &classification
	state.last = document
	if (provider == ProviderTLS || provider == ProviderReplay) && document.Type == ContentHTML {
		plain := document
		state.plain = &plain
	}
	if classification.Kind == Blocked {
		state.blocked = true
		if classification.Vendor != "" {
			state.vendor = classification.Vendor
		}
	}
	antiBot := classification.Vendor
	if antiBot == "" {
		antiBot = DetectAntiBot(document)
	}
	outcome := string(classification.Kind)
	if classification.Kind == Accept {
		outcome = "ok"
	}
	state.attempts = append(state.attempts, Attempt{
		Provider:       provider,
		Outcome:        outcome,
		Status:         document.StatusCode,
		DurationMS:     duration,
		Detail:         classification.Reason,
		Classification: string(classification.Kind),
		RenderScore:    classification.RenderScore,
		AntiBot:        antiBot,
	})
	return document, classification, true
}

func (s *Service) resolveDocument(state *runState, document Document, classification Verdict) (Result, bool) {
	if classification.Kind != Accept {
		return Result{}, false
	}

	switch document.Type {
	case ContentText, ContentPDF:
		if strings.TrimSpace(document.Text) == "" {
			state.markLastAttempt("empty", fmt.Sprintf("%s response has no extractable text", document.Type))
			return Result{}, false
		}
		return successResult(*state, document, bounded(document.Text, state.maxCharacters), nil, document.Title), true
	case ContentHTML:
		extracted, err := ExtractHTML(document.HTML, document.FinalURL, state.mode)
		if err != nil || strings.TrimSpace(extracted.Content) == "" {
			state.markLastAttempt("empty", "no readable content")
			return Result{}, false
		}
		title := document.Title
		if title == "" {
			title = extracted.Title
		}
		if document.Provider == ProviderTLS && state.provisional == nil {
			held := &provisionalContent{document: document, content: extracted.Content, links: extracted.Links, title: title}
			if extracted.ReadableCharacters < thinContentCharacters && extracted.ScriptCount >= thinContentScripts {
				held.thin = true
				state.provisional = held
				state.markLastAttempt("thin", fmt.Sprintf("little readable content with %d scripts", extracted.ScriptCount))
				return Result{}, false
			}
			if classification.ClientApp && s.browser != nil {
				state.provisional = held
				state.markLastAttempt("ok", "client-rendered app; comparing with the browser render")
				return Result{}, false
			}
		}
		if document.Provider == ProviderLightpanda && extracted.ReadableCharacters < thinContentCharacters && extracted.ScriptCount >= thinContentScripts {
			state.markLastAttempt("thin", fmt.Sprintf("little readable content with %d scripts; trying Chrome", extracted.ScriptCount))
			return Result{}, false
		}
		return successResult(*state, document, bounded(extracted.Content, state.maxCharacters), extracted.Links, title), true
	default:
		return Result{}, false
	}
}

type provisionalContent struct {
	document Document
	content  string
	links    []string
	title    string
	thin     bool
}

type runState struct {
	target              string
	host                string
	tried               map[Provider]bool
	attempts            []Attempt
	last                Document
	vendor              string
	deferOnCapacity     bool
	capacityErr         error
	certificateRejected bool
	maxCharacters       int
	mode                Mode
	provisional         *provisionalContent
	lightweight         bool
	dns                 *DNSRecord
	plain               *Document
	blocked             bool
}

func (r *runState) markLastAttempt(outcome string, detail string) {
	if last := len(r.attempts) - 1; last >= 0 {
		r.attempts[last].Outcome = outcome
		r.attempts[last].Detail = detail
	}
}

func newRunState(input string, options Options) (runState, error) {
	if options.MaxCharacters < 0 {
		return runState{}, errors.New("extract: max characters must not be negative")
	}
	mode, err := ParseMode(string(options.Mode))
	if err != nil {
		return runState{}, err
	}
	target, err := parseURL(input)
	if err != nil {
		return runState{}, err
	}
	return runState{target: target.String(), host: target.Hostname(), tried: make(map[Provider]bool), maxCharacters: options.MaxCharacters, mode: mode}, nil
}

func needsBrowserResult(state runState) Result {
	return Result{
		URL:         state.target,
		ContentType: ContentUnknown,
		Outcome:     OutcomeNeedsBrowser,
		Links:       []string{},
		Attempts:    state.attempts,
		DNS:         state.dns,
		Plain:       state.plain,
	}
}

func successResult(state runState, document Document, content string, links []string, title string) Result {
	if links == nil {
		links = []string{}
	}
	return Result{
		URL:         state.target,
		FinalURL:    document.FinalURL,
		Title:       title,
		Content:     content,
		ContentType: document.Type,
		Provider:    document.Provider,
		Outcome:     "ok",
		Links:       links,
		Attempts:    state.attempts,
		DNS:         state.dns,
		Document:    document,
		Plain:       state.plain,
	}
}

func failedResult(state runState, document Document, outcome string) Result {
	return Result{
		URL:         state.target,
		FinalURL:    document.FinalURL,
		Title:       document.Title,
		Content:     "",
		ContentType: document.Type,
		Provider:    document.Provider,
		Outcome:     outcome,
		Links:       []string{},
		Attempts:    state.attempts,
		DNS:         state.dns,
		Document:    document,
		Plain:       state.plain,
	}
}

func parseURL(input string) (*url.URL, error) {
	if !strings.Contains(input, "://") {
		input = "https://" + input
	}
	parsed, err := url.ParseRequestURI(input)
	if err != nil {
		return nil, fmt.Errorf("extract: invalid URL: %w", err)
	}
	if parsed.Hostname() == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("extract: URL must be absolute HTTP(S)")
	}
	return parsed, nil
}

func bounded(content string, limit int) string {
	content = strings.TrimSpace(content)
	if limit == 0 {
		return content
	}
	runes := []rune(content)
	if len(runes) <= limit {
		return content
	}
	return string(runes[:limit]) + "\n\n[truncated]"
}

func concise(err error) string {
	message := err.Error()
	if index := strings.IndexByte(message, '\n'); index >= 0 {
		message = message[:index]
	}
	if len(message) > 300 {
		message = message[:300]
	}
	return message
}
