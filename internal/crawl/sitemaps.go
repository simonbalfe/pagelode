package crawl

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

const maxChildSitemapFailures = 2

var (
	pageSitemap    = regexp.MustCompile(`(?i)(^|[^a-z])(pages?|main|site)([^a-z]|$)`)
	contentSitemap = regexp.MustCompile(`(?i)(^|[^a-z])(posts?|products?|blogs?|category|categories|tags?|authors?|news|articles?)([^a-z]|$)`)
)

type sitemapWalk struct {
	queue         []string
	roots         map[string]bool
	visited       map[string]bool
	seen          map[string]bool
	files         int
	childFailures int
}

func (r *run) sitemaps(ctx context.Context) {
	started := time.Now()
	options := r.crawler.options
	walk := newSitemapWalk(r.sitemapRoots())
	for len(walk.queue) > 0 && walk.files < options.SitemapFiles && len(r.sitemapLinks) < options.SitemapURLs && time.Since(started) < options.SitemapBudget && ctx.Err() == nil {
		target := walk.next()
		child := !walk.roots[target]
		if walk.visited[target] || child && walk.childFailures >= maxChildSitemapFailures {
			continue
		}
		walk.visited[target] = true
		walk.files++
		body, ok := r.sitemapBody(ctx, target)
		walk.recordFetch(child, ok)
		if !ok {
			continue
		}
		urls, indexes, lastmods := links.SitemapURLs(body)
		walk.enqueueIndexes(indexes, target)
		r.addSitemapURLs(&walk, target, urls, lastmods)
	}
}

func (r *run) sitemapRoots() []string {
	base := origin(r.homeURL)
	queue := []string{base + "/sitemap.xml"}
	for _, line := range strings.Split(r.robots, "\n") {
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "sitemap") {
			if normalized, ok := links.Normalize(strings.TrimSpace(value), base); ok && !slices.Contains(queue, normalized) {
				queue = append(queue, normalized)
			}
		}
	}
	return queue
}

func newSitemapWalk(queue []string) sitemapWalk {
	roots := map[string]bool{}
	for _, target := range queue {
		roots[target] = true
	}
	return sitemapWalk{queue: queue, roots: roots, visited: map[string]bool{}, seen: map[string]bool{}}
}

func (w *sitemapWalk) next() string {
	next := 0
	for i := range w.queue {
		if sitemapPriority(w.queue[i]) < sitemapPriority(w.queue[next]) {
			next = i
		}
	}
	target := w.queue[next]
	w.queue = slices.Delete(w.queue, next, next+1)
	return target
}

func (w *sitemapWalk) recordFetch(child, ok bool) {
	switch {
	case !child:
	case ok:
		w.childFailures = 0
	default:
		w.childFailures++
	}
}

func (w *sitemapWalk) enqueueIndexes(indexes []string, target string) {
	for _, index := range indexes {
		if normalized, ok := links.Normalize(index, target); ok && !w.visited[normalized] {
			w.queue = append(w.queue, normalized)
		}
	}
}

func (r *run) sitemapBody(ctx context.Context, target string) (string, bool) {
	body, ok := r.textResource(ctx, target)
	lower := strings.ToLower(body)
	if !ok || !strings.Contains(lower, "<urlset") && !strings.Contains(lower, "<sitemapindex") {
		return "", false
	}
	return body, true
}

func (r *run) addSitemapURLs(walk *sitemapWalk, target string, urls []string, lastmods map[string]string) {
	site := links.RegisteredDomain(r.site.FinalDomain)
	for _, raw := range urls {
		if len(r.sitemapLinks) >= r.crawler.options.SitemapURLs {
			return
		}
		normalized, ok := links.Normalize(raw, target)
		if !ok || walk.seen[normalized] {
			continue
		}
		walk.seen[normalized] = true
		domain := links.RegisteredDomain(hostname(normalized))
		r.sitemapLinks = append(r.sitemapLinks, model.Link{
			SourceURL:     target,
			HrefRaw:       raw,
			URLNormalized: normalized,
			LinkDomain:    domain,
			IsInternal:    site != "" && domain == site,
			Region:        model.RegionSitemap,
			Lastmod:       sitemapTime(lastmods[raw]),
		})
	}
}

func sitemapPriority(raw string) int {
	name := urlPath(raw)
	switch {
	case pageSitemap.MatchString(name):
		return 0
	case contentSitemap.MatchString(name):
		return 2
	}
	return 1
}

func sitemapTime(value string) *time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05", "2006-01-02"} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	return nil
}
