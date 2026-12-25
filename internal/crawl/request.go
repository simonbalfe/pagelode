package crawl

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/links"
)

var retryDelays = []time.Duration{5 * time.Second, 30 * time.Second}

type response struct {
	status  int
	headers map[string]string
	retry   bool
	bytes   int
	err     string
}

func (r *run) request(ctx context.Context, target, method string, optional bool, call func(context.Context) response) response {
	for attempt := 0; ; attempt++ {
		started := time.Now()
		result := r.once(ctx, target, call)
		r.logRequest(target, method, started, attempt, result)
		if !result.retry || ctx.Err() != nil {
			return result
		}
		if attempt >= len(retryDelays) {
			r.retriesSpent = true
		}
		if optional || r.retriesSpent {
			return result
		}
		wait := retryAfter(result.headers, retryDelays[attempt], r.crawler.options.RetryWaitMax, time.Now())
		if sleep(ctx, wait) != nil {
			return result
		}
	}
}

func (r *run) logRequest(target, method string, started time.Time, attempt int, result response) {
	attrs := []any{"company_id", r.input.CompanyID, "url", target, "status", result.status, "method", method, "ms", time.Since(started).Milliseconds(), "bytes", result.bytes, "attempt", attempt + 1}
	if result.err != "" {
		attrs = append(attrs, "error", result.err)
	}
	slog.Info("crawl page", attrs...)
}

func (r *run) once(ctx context.Context, target string, call func(context.Context) response) response {
	domain := links.RegisteredDomain(hostname(target))
	g := r.crawler.gate(&r.leases, domain)
	if err := acquire(ctx, g.token); err != nil {
		return response{err: err.Error()}
	}
	defer func() {
		g.last = time.Now()
		<-g.token
	}()
	if err := r.politeDelay(ctx, g); err != nil {
		return response{err: err.Error()}
	}
	h := r.crawler.hostSlots(&r.leases, r.slotKey(domain))
	if err := acquire(ctx, h.slots); err != nil {
		return response{err: err.Error()}
	}
	defer func() { <-h.slots }()
	pageCtx, cancel := context.WithTimeout(ctx, r.crawler.options.PageTimeout)
	defer cancel()
	return call(pageCtx)
}

func (r *run) politeDelay(ctx context.Context, g *domainGate) error {
	if g.last.IsZero() {
		return nil
	}
	if wait := time.Until(g.last.Add(r.crawler.delay())); wait > 0 {
		return sleep(ctx, wait)
	}
	return nil
}

func (r *run) slotKey(domain string) string {
	if r.hostKey == "" {
		return domain
	}
	return r.hostKey
}

func retryAfter(headers map[string]string, fallback, limit time.Duration, now time.Time) time.Duration {
	value := strings.TrimSpace(fetch.HeaderValue(headers, "retry-after"))
	if value == "" {
		return min(fallback, limit)
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return min(time.Duration(seconds)*time.Second, limit)
	}
	if at, err := http.ParseTime(value); err == nil {
		if wait := at.Sub(now); wait > 0 {
			return min(wait, limit)
		}
		return 0
	}
	return min(fallback, limit)
}
