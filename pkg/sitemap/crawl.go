package sitemap

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/jsscan"
)

const (
	defaultDepth       = 2
	maximumDepth       = 5
	crawlBatchSize     = 6
	maximumCrawlPages  = 200
	maximumRenders     = 25
	maximumExplores    = 5
	maximumScripts     = 20
	maximumEndpoints   = 200
	shapeSampleLimit   = 20
	similarityDistance = 3
	similarityMinText  = 200
	templateThreshold  = 10
	browserTimeout     = 45 * time.Second
)

const (
	renderNever  = "never"
	renderAuto   = "auto"
	renderAlways = "always"
)

type Browser interface {
	Fetch(context.Context, string, fetch.Session) (fetch.Document, error)
	Explore(context.Context, string, fetch.Session, fetch.ExploreOptions) (fetch.Document, error)
}

type crawlTarget struct {
	url   string
	depth int
}

type scriptRef struct {
	url  string
	page string
}

type crawled struct {
	target   crawlTarget
	document fetch.Document
	rendered bool
	err      error
}

type crawler struct {
	service  *Service
	run      *run
	rules    robotsRules
	queued   map[string]bool
	scripts  map[string]bool
	sampler  *Sampler
	index    *DuplicateIndex
	renders  atomic.Int32
	explores atomic.Int32
}

func (s *Service) crawl(ctx context.Context, current *run, start string, rules robotsRules) error {
	c := &crawler{
		service: s,
		run:     current,
		rules:   rules,
		queued:  map[string]bool{},
		scripts: map[string]bool{},
		sampler: NewSampler(shapeSampleLimit),
		index:   NewDuplicateIndex(similarityDistance),
	}
	if (current.request.Render != renderNever) && s.browser == nil {
		current.warn("browser rendering is unavailable; pages were loaded over HTTP only")
	}
	c.queued[current.scope.normalize(start, start)] = true

	level := []crawlTarget{{url: start}}
	for depth := 0; depth < current.request.Depth && len(level) > 0; depth++ {
		expand := depth+1 < current.request.Depth
		var next []crawlTarget
		var scripts []scriptRef
		for len(level) > 0 && !current.full() && ctx.Err() == nil {
			if current.report.Summary.PagesCrawled >= maximumCrawlPages {
				current.warn("crawl page limit reached")
				break
			}
			size := min(crawlBatchSize, len(level), maximumCrawlPages-current.report.Summary.PagesCrawled)
			batch := level[:size]
			level = level[size:]
			for _, result := range c.fetchAll(ctx, batch) {
				if errors.Is(result.err, fetch.ErrSaturated) {
					return result.err
				}
				c.consume(result, expand, &next, &scripts)
			}
		}
		if err := c.readScripts(ctx, scripts); err != nil {
			return err
		}
		level = next
	}
	return nil
}

func (c *crawler) fetchAll(ctx context.Context, targets []crawlTarget) []crawled {
	results := make([]crawled, len(targets))
	done := make(chan struct{}, len(targets))
	for i, target := range targets {
		go func() {
			results[i] = c.fetch(ctx, target)
			done <- struct{}{}
		}()
	}
	for range targets {
		<-done
	}
	return results
}

func (c *crawler) fetch(ctx context.Context, target crawlTarget) crawled {
	request := c.run.request
	browser := c.service.browser
	if browser != nil && request.Explore && c.explores.Add(1) <= maximumExplores {
		document, err := c.service.runBrowser(ctx, func(ctx context.Context) (fetch.Document, error) {
			return browser.Explore(ctx, target.url, fetch.Session{}, fetch.ExploreOptions{})
		})
		if err == nil || errors.Is(err, fetch.ErrSaturated) {
			return crawled{target: target, document: document, rendered: true, err: err}
		}
	} else if browser != nil && request.Render == renderAlways && c.renders.Add(1) <= maximumRenders {
		document, err := c.service.runBrowser(ctx, func(ctx context.Context) (fetch.Document, error) {
			return browser.Fetch(ctx, target.url, fetch.Session{})
		})
		if err == nil || errors.Is(err, fetch.ErrSaturated) {
			return crawled{target: target, document: document, rendered: true, err: err}
		}
	}

	document, err := c.service.load(ctx, target.url)
	if err == nil && browser != nil && request.Render == renderAuto && document.Type == fetch.ContentHTML &&
		fetch.Classify(document).Kind == fetch.NeedsRender && c.renders.Add(1) <= maximumRenders {
		rendered, renderErr := c.service.runBrowser(ctx, func(ctx context.Context) (fetch.Document, error) {
			return browser.Fetch(ctx, target.url, fetch.Session{})
		})
		if renderErr == nil {
			return crawled{target: target, document: rendered, rendered: true}
		}
		if errors.Is(renderErr, fetch.ErrSaturated) {
			return crawled{target: target, err: renderErr}
		}
	}
	return crawled{target: target, document: document, err: err}
}

func (c *crawler) consume(result crawled, expand bool, next *[]crawlTarget, scripts *[]scriptRef) {
	r := c.run
	document, target := result.document, result.target
	if r.request.Types && result.err == nil {
		r.markDead(target.url, document)
	}
	if result.err != nil || document.StatusCode >= 400 {
		if target.depth == 0 {
			r.warn("start page could not be loaded")
		}
		return
	}
	finalURL := document.FinalURL
	if finalURL == "" {
		finalURL = target.url
	}
	normalized := r.scope.normalize(finalURL, finalURL)
	if normalized == "" {
		if target.depth == 0 {
			r.warn("start page redirected outside the mapped site")
		}
		return
	}
	r.report.Summary.PagesCrawled++
	if result.rendered {
		r.report.Summary.PagesRendered++
	}
	source := sourceLink
	switch {
	case result.rendered:
		source = sourceRendered
	case target.depth == 0:
		source = sourcePage
	}
	if target.depth == 0 {
		r.pageRead = true
		r.add(normalized, source, "")
	}
	if document.Type != fetch.ContentHTML {
		return
	}
	if target.depth == 0 && r.request.Types {
		r.startHTML, r.startURL = document.HTML, finalURL
	}

	duplicate := false
	if text := PageText(document.HTML); len(text) >= similarityMinText {
		duplicate = c.index.Seen(Fingerprint(text))
	}
	for _, href := range pageLinks(document.HTML) {
		link := r.scope.normalize(href, finalURL)
		r.add(link, source, "")
		if expand && !duplicate {
			c.enqueue(link, target.depth+1, next)
		}
	}
	for _, explored := range document.ExploredURLs {
		link := r.scope.normalize(explored, finalURL)
		r.add(link, sourceExplore, "")
		if expand && !duplicate {
			c.enqueue(link, target.depth+1, next)
		}
	}

	if base, err := url.Parse(finalURL); err == nil {
		for _, script := range jsscan.ScriptURLs(document.HTML, base) {
			if !c.scripts[script] && len(c.scripts) < maximumScripts {
				c.scripts[script] = true
				*scripts = append(*scripts, scriptRef{url: script, page: finalURL})
			}
		}
	}
	r.addEndpoints(jsscan.Endpoints(jsscan.Inline(document.HTML)), finalURL)
}

func (c *crawler) enqueue(link string, depth int, next *[]crawlTarget) {
	if link == "" || c.queued[link] || !c.run.permitted(link) {
		return
	}
	if c.rules.blocks(link) {
		c.queued[link] = true
		c.run.report.Summary.RobotsSkipped++
		return
	}
	if !c.sampler.Allow(link) {
		return
	}
	c.queued[link] = true
	*next = append(*next, crawlTarget{url: link, depth: depth})
}

func (c *crawler) readScripts(ctx context.Context, scripts []scriptRef) error {
	if len(scripts) == 0 || ctx.Err() != nil {
		return nil
	}
	targets := make([]string, len(scripts))
	for i, script := range scripts {
		targets[i] = script.url
	}
	for i, result := range c.service.loadAll(ctx, targets) {
		if errors.Is(result.err, fetch.ErrSaturated) {
			return result.err
		}
		if result.err != nil || result.document.StatusCode >= 400 {
			continue
		}
		source := result.document.Text
		if source == "" {
			source = result.document.HTML
		}
		c.run.addEndpoints(jsscan.Endpoints(source), scripts[i].page)
	}
	return nil
}

func (s *Service) runBrowser(ctx context.Context, call func(context.Context) (fetch.Document, error)) (fetch.Document, error) {
	pageCtx, cancel := context.WithTimeout(ctx, browserTimeout)
	defer cancel()
	var document fetch.Document
	err := s.limiter.Run(pageCtx, func() error {
		var err error
		document, err = call(pageCtx)
		return err
	})
	return document, err
}

func (r *run) addEndpoints(endpoints []jsscan.Endpoint, base string) {
	for _, found := range endpoints {
		endpoint := strings.ReplaceAll(r.scope.normalize(found.URL, base), "%7Bparam%7D", jsscan.Placeholder)
		if endpoint == "" {
			continue
		}
		if !r.endpointSeen[endpoint] {
			if len(r.report.Endpoints) >= maximumEndpoints {
				continue
			}
			r.endpointSeen[endpoint] = true
			r.report.Endpoints = append(r.report.Endpoints, endpoint)
		}
		if found.Method == "" || slices.Contains(r.report.EndpointMethods[endpoint], found.Method) {
			continue
		}
		if r.report.EndpointMethods == nil {
			r.report.EndpointMethods = map[string][]string{}
		}
		r.report.EndpointMethods[endpoint] = append(r.report.EndpointMethods[endpoint], found.Method)
	}
}
