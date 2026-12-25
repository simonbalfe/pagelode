package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/llm"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	freshDirectory     = "fresh"
	freshTimeout       = 15 * time.Second
	freshRegistrySlots = 4
	dnsTimeout         = 10 * time.Second
	deepFetchLimit     = 4
	deepPageChars      = 3000
	statePageChars     = 3000
	assetPattern       = ".pdf .png .jpg .jpeg .gif .svg .webp .zip .mp4 .css .js .xml .ico"
)

type DeepPage struct {
	URL  string `json:"url"`
	Text string `json:"text"`
}

type DNSRecords struct {
	Domain       string   `json:"domain"`
	MX           []string `json:"mx"`
	TXT          []string `json:"txt"`
	DMARC        []string `json:"dmarc"`
	NS           []string `json:"ns"`
	Registration string   `json:"registration,omitempty"`
	AdLibrary    []string `json:"ad_library,omitempty"`
}

type StateCheck struct {
	Requested   string   `json:"requested"`
	Status      int      `json:"status"`
	FinalURL    string   `json:"final_url"`
	Title       string   `json:"title"`
	Error       string   `json:"error"`
	NameServers []string `json:"name_servers"`
	Text        string   `json:"text"`
}

type Fresh struct {
	Deep        []DeepPage  `json:"deep,omitempty"`
	Picked      []string    `json:"picked,omitempty"`
	PickCostUSD float64     `json:"pick_cost_usd,omitempty"`
	DNS         *DNSRecords `json:"dns,omitempty"`
	State       *StateCheck `json:"state,omitempty"`
}

type freshFetcher struct {
	client    *fetch.HTTPClient
	hints     []string
	maxDeep   int
	picker    *llm.Client
	onSpend   func(float64)
	resolver  *net.Resolver
	registry  *fetch.Registry
	adLibrary *fetch.AdLibrary
}

func newFreshFetcher(hints []string, maxDeep int, picker *llm.Client, adLibrary *fetch.AdLibrary) *freshFetcher {
	return &freshFetcher{client: fetch.NewHTTPClient("").WithTimeout(freshTimeout), hints: hints, maxDeep: maxDeep, picker: picker, resolver: net.DefaultResolver, registry: fetch.NewRegistry(fetch.RegistryOptions{Concurrency: freshRegistrySlots, Timeout: freshTimeout}), adLibrary: adLibrary}
}

func (f *freshFetcher) load(ctx context.Context, run string, site PlanSite, snapshot model.Snapshot, questions []string, needsDNS bool) (Fresh, error) {
	path := filepath.Join(run, freshDirectory, safeName(site.CompanyID)+".json")
	var fresh Fresh
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &fresh); err != nil {
			return fresh, fmt.Errorf("audit: fresh %s: %w", site.CompanyID, err)
		}
		return fresh, nil
	}
	if site.Random {
		fresh.Picked, fresh.PickCostUSD = f.pickTargets(ctx, snapshot, questions)
		if f.onSpend != nil {
			f.onSpend(fresh.PickCostUSD)
		}
		fresh.Deep = f.deepPages(ctx, snapshot, fresh.Picked)
	}
	dnsFailed := false
	if needsDNS {
		records, err := f.records(ctx, snapshot)
		if err != nil {
			slog.Warn("audit_dns_failed", "company_id", site.CompanyID, "error", err.Error())
			dnsFailed = true
		} else {
			fresh.DNS = records
		}
	}
	if site.State {
		fresh.State = f.state(ctx, site)
	}
	if err := ctx.Err(); err != nil {
		return fresh, err
	}
	if dnsFailed {
		return fresh, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fresh, fmt.Errorf("audit: fresh: %w", err)
	}
	return fresh, writeJSON(path, fresh)
}

func safeName(value string) string {
	return strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(value)
}

func (f *freshFetcher) deepPages(ctx context.Context, snapshot model.Snapshot, picked []string) []DeepPage {
	targets := append([]string{}, picked...)
	for _, target := range deepTargets(snapshot, f.hints, f.maxDeep) {
		if len(targets) >= f.maxDeep {
			break
		}
		if !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}
	fetched := make([]*DeepPage, len(targets))
	slots := make(chan struct{}, deepFetchLimit)
	var group sync.WaitGroup
	for index, target := range targets {
		slots <- struct{}{}
		group.Go(func() {
			defer func() { <-slots }()
			fetched[index] = f.deepPage(ctx, target)
		})
	}
	group.Wait()
	var pages []DeepPage
	for _, page := range fetched {
		if page != nil {
			pages = append(pages, *page)
		}
	}
	return pages
}

func (f *freshFetcher) deepPage(ctx context.Context, target string) *DeepPage {
	document, err := f.client.Fetch(ctx, target, fetch.Session{})
	if err != nil || document.StatusCode >= 400 || document.HTML == "" {
		return nil
	}
	content, err := fetch.ExtractHTML(document.HTML, document.FinalURL, fetch.ModeFull)
	if err != nil {
		return nil
	}
	return &DeepPage{URL: document.FinalURL, Text: truncate(cleanMarkdown(content.Content), deepPageChars)}
}

type deepCandidate struct {
	url    string
	anchor string
	score  int
}

func deepCandidates(snapshot model.Snapshot, hints []string) []deepCandidate {
	crawled := map[string]bool{}
	for _, page := range snapshot.Pages {
		crawled[strings.TrimSuffix(strings.ToLower(pageAddress(page)), "/")] = true
		crawled[strings.TrimSuffix(strings.ToLower(page.RequestedURL), "/")] = true
	}
	var candidates []deepCandidate
	seen := map[string]bool{}
	for _, link := range snapshot.Links {
		target := link.URLNormalized
		key := strings.TrimSuffix(strings.ToLower(target), "/")
		if !link.IsInternal || seen[key] || crawled[key] || isAsset(target) {
			continue
		}
		seen[key] = true
		candidates = append(candidates, deepCandidate{url: target, anchor: link.AnchorText, score: hintScore(link, hints)})
	}
	slices.SortStableFunc(candidates, func(a, b deepCandidate) int {
		if a.score != b.score {
			return b.score - a.score
		}
		return len(a.url) - len(b.url)
	})
	return candidates
}

func deepTargets(snapshot model.Snapshot, hints []string, limit int) []string {
	targets := make([]string, 0, limit)
	for _, candidate := range deepCandidates(snapshot, hints) {
		if candidate.score == 0 || len(targets) == limit {
			break
		}
		targets = append(targets, candidate.url)
	}
	return targets
}

func isAsset(target string) bool {
	parsed, err := url.Parse(target)
	if err != nil {
		return true
	}
	extension := strings.ToLower(filepath.Ext(parsed.Path))
	return extension != "" && strings.Contains(assetPattern, extension)
}

func hintScore(link model.Link, hints []string) int {
	parsed, err := url.Parse(link.URLNormalized)
	if err != nil {
		return 0
	}
	path, anchor := strings.ToLower(parsed.Host+parsed.Path), strings.ToLower(link.AnchorText)
	score := 0
	for _, hint := range hints {
		if strings.Contains(path, hint) {
			score += 2
		}
		if strings.Contains(anchor, hint) {
			score++
		}
	}
	return score
}

func (f *freshFetcher) records(ctx context.Context, snapshot model.Snapshot) (*DNSRecords, error) {
	domain := snapshot.Site.FinalDomain
	if snapshot.Site.MailDNS != nil && snapshot.Site.MailDNS.Domain != "" {
		domain = snapshot.Site.MailDNS.Domain
	}
	records := &DNSRecords{Domain: domain}
	var err error
	if records.MX, err = f.mailServers(ctx, domain); err != nil {
		return nil, fmt.Errorf("mx %s: %w", domain, err)
	}
	if records.TXT, err = f.textRecords(ctx, domain); err != nil {
		return nil, fmt.Errorf("txt %s: %w", domain, err)
	}
	if records.DMARC, err = f.textRecords(ctx, "_dmarc."+domain); err != nil {
		return nil, fmt.Errorf("dmarc %s: %w", domain, err)
	}
	if records.NS, err = f.nameServers(ctx, domain); err != nil {
		return nil, fmt.Errorf("ns %s: %w", domain, err)
	}
	records.Registration = f.registration(ctx, domain)
	records.AdLibrary = f.liveAds(ctx, snapshot.Site)
	return records, nil
}

func (f *freshFetcher) liveAds(ctx context.Context, site model.Site) []string {
	if f.adLibrary == nil || len(site.AdLibraries) == 0 {
		return []string{"(not checked)"}
	}
	query := site.AdLibraries[0].Query
	ads, err := f.adLibrary.ActiveAds(ctx, query)
	if err != nil {
		return []string{"(lookup failed)"}
	}
	lines := []string{"meta, live ads found by searching " + query + ":"}
	for _, ad := range ads {
		lines = append(lines, fmt.Sprintf("- page %q, live since %s, links: %s", ad.PageName, ad.StartDate.Format("2006-01-02"), strings.Join(ad.Links, " ")))
	}
	if len(ads) == 0 {
		lines = append(lines, "- (none)")
	}
	return lines
}

func (f *freshFetcher) registration(ctx context.Context, domain string) string {
	registration, err := f.registry.Registered(ctx, domain)
	if err != nil {
		return "(none)"
	}
	return registration.Source + " " + registration.Date.UTC().Format(time.RFC3339) + " " + registration.URL
}

func dnsLookup[T any](ctx context.Context, call func(context.Context) (T, error)) (T, error) {
	lookup, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()
	value, err := call(lookup)
	var failure *net.DNSError
	if errors.As(err, &failure) && failure.IsNotFound {
		var empty T
		return empty, nil
	}
	return value, err
}

func (f *freshFetcher) mailServers(ctx context.Context, domain string) ([]string, error) {
	records, err := dnsLookup(ctx, func(lookup context.Context) ([]*net.MX, error) { return f.resolver.LookupMX(lookup, domain) })
	if err != nil {
		return nil, err
	}
	hosts := make([]string, 0, len(records))
	for _, record := range records {
		hosts = append(hosts, strings.TrimSuffix(strings.ToLower(record.Host), "."))
	}
	return hosts, nil
}

func (f *freshFetcher) textRecords(ctx context.Context, name string) ([]string, error) {
	return dnsLookup(ctx, func(lookup context.Context) ([]string, error) { return f.resolver.LookupTXT(lookup, name) })
}

func (f *freshFetcher) nameServers(ctx context.Context, domain string) ([]string, error) {
	servers, err := dnsLookup(ctx, func(lookup context.Context) ([]*net.NS, error) { return f.resolver.LookupNS(lookup, domain) })
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(servers))
	for _, server := range servers {
		names = append(names, strings.TrimSuffix(strings.ToLower(server.Host), "."))
	}
	return names, nil
}

func (f *freshFetcher) state(ctx context.Context, site PlanSite) *StateCheck {
	requested := site.Website
	if !strings.Contains(requested, "://") {
		requested = "https://" + requested
	}
	check := &StateCheck{Requested: requested}
	check.NameServers, _ = f.nameServers(ctx, strings.TrimPrefix(site.Website, "www."))
	document, err := f.client.Fetch(ctx, requested, fetch.Session{})
	if err != nil {
		check.Error = err.Error()
		return check
	}
	check.Status, check.FinalURL, check.Title = document.StatusCode, document.FinalURL, document.Title
	if content, err := fetch.ExtractHTML(document.HTML, document.FinalURL, fetch.ModeFull); err == nil {
		check.Text = truncate(cleanMarkdown(content.Content), statePageChars)
	}
	return check
}
