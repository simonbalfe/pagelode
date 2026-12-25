package crawl

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/model"
)

type run struct {
	crawler      *Crawler
	input        Input
	site         model.Site
	started      time.Time
	host         string
	hostKey      string
	origin       string
	homeURL      string
	homeSession  fetch.Session
	homePage     built
	originalHome *built
	headless     bool
	pages        []model.Page
	pageIndex    map[string]int
	links        []model.Link
	sitemapLinks []model.Link
	robots       string
	llms         string
	rss          string
	timings      map[string]int64
	pageCounters map[string]int
	leases       leases
	retriesSpent bool
}

var loggedPhases = []string{"triage", "language", "resources", "sitemaps", "pages"}

func (c *Crawler) Crawl(ctx context.Context, input Input) (Output, error) {
	r, err := c.newRun(input)
	if err != nil {
		return Output{}, err
	}
	defer c.release(&r.leases)
	if err := r.runPhases(ctx); err != nil {
		return Output{}, err
	}
	r.finish()
	r.logSite()
	return Output{Site: r.site, Pages: r.pages, Links: r.links, Robots: r.robots, LLMs: r.llms, RSS: r.rss}, nil
}

func (c *Crawler) newRun(input Input) (*run, error) {
	host, err := normalizeWebsite(input.Website)
	if err != nil {
		return nil, err
	}
	crawlID, err := newUUID()
	if err != nil {
		return nil, err
	}
	started := time.Now()
	return &run{
		crawler: c,
		input:   input,
		host:    host,
		started: started,
		site: model.Site{
			CompanyID:      input.CompanyID,
			Website:        input.Website,
			CrawlID:        crawlID,
			CrawlStatus:    model.StatusInProgress,
			CrawlAttempts:  input.Attempt + 1,
			CrawlStartedAt: started.UTC(),
		},
		timings:      make(map[string]int64),
		pageCounters: make(map[string]int),
		leases:       leases{gates: map[string]*domainGate{}, hosts: map[string]*hostSlots{}},
		pageIndex:    make(map[string]int),
	}, nil
}

func (r *run) runPhases(ctx context.Context) error {
	siteCtx, cancel := context.WithTimeout(ctx, r.crawler.options.SiteTimeout)
	defer cancel()
	proceed := r.timed("triage", func() bool { return r.triage(siteCtx) })
	if ctx.Err() != nil {
		return fmt.Errorf("crawl %s: %w", r.host, ctx.Err())
	}
	if proceed {
		registered := r.lookupRegistration(siteCtx)
		defer r.awaitRegistration(registered)
		advertised := r.lookupAdLibrary(siteCtx)
		defer r.awaitAdLibrary(advertised)
		r.timed("language", func() bool { r.language(siteCtx); return true })
		r.timed("resources", func() bool { r.resources(siteCtx); return true })
		r.timed("pages", func() bool { r.crawlPages(siteCtx); return true })
		if ctx.Err() != nil {
			return fmt.Errorf("crawl %s: %w", r.host, ctx.Err())
		}
		r.site.CrawlStatus = model.StatusPagesCrawled
	}
	r.markSiteTimeout(siteCtx)
	return nil
}

func (r *run) markSiteTimeout(siteCtx context.Context) {
	if siteCtx.Err() == nil {
		return
	}
	r.site.SiteTimeout = true
	if r.site.CrawlStatus == model.StatusInProgress {
		r.site.CrawlStatus = model.StatusError
		r.site.LastError = fmt.Sprintf("site timeout after %s during triage", r.crawler.options.SiteTimeout)
	}
}

func (r *run) timed(phase string, work func() bool) bool {
	started := time.Now()
	result := work()
	r.timings[phase] = time.Since(started).Milliseconds()
	return result
}

func (r *run) logSite() {
	attrs := []any{"company_id", r.input.CompanyID, "crawl_id", r.site.CrawlID, "website", r.host, "status", r.site.CrawlStatus, "pages_found", r.site.PagesFound, "pages_crawled", r.site.PagesCrawled, "site_timeout", r.site.SiteTimeout, "total_ms", time.Since(r.started).Milliseconds()}
	for _, phase := range loggedPhases {
		if ms, ok := r.timings[phase]; ok {
			attrs = append(attrs, phase+"_ms", ms)
		}
	}
	slog.Info("crawl site", attrs...)
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("crawl: generate crawl id: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
