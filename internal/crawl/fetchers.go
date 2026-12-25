package crawl

import (
	"context"
	"net/http"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/model"
)

type fetched struct {
	doc      fetch.Document
	raw      string
	result   fetch.Result
	variants []model.Variant
	method   string
	ms       int64
	err      string
	checked  challengeResult
	page     parsed
}

func (f fetched) ok() bool {
	return f.doc.StatusCode != 0
}

func (f fetched) response(challenged bool) response {
	if !f.ok() {
		return response{err: f.err}
	}
	status := f.doc.StatusCode
	return response{
		status:  status,
		headers: f.doc.Headers,
		retry:   (status == http.StatusTooManyRequests || status >= 500) && !challenged,
		bytes:   len(f.doc.HTML) + len(f.doc.Text),
		err:     f.err,
	}
}

func (r *run) plain(ctx context.Context, target string, optional bool) fetched {
	var out fetched
	r.request(ctx, target, model.FetchHTTP, optional, func(ctx context.Context) response {
		started := time.Now()
		result, err := r.crawler.extractor.ExtractHTTP(ctx, target)
		out = fetched{method: model.FetchHTTP, result: result, ms: time.Since(started).Milliseconds()}
		if err != nil {
			out.err = err.Error()
			return out.response(false)
		}
		out.doc = plainDocument(result)
		if !out.ok() {
			out.err = attemptError(result)
		}
		out.page = parse(out.doc.HTML)
		out.checked = challenge(out.doc, out.page)
		return out.response(out.checked.found)
	})
	return out
}

func (r *run) rendered(ctx context.Context, target string, optional bool) fetched {
	if skipped, ok := r.skipRender(); ok {
		return skipped
	}
	var out fetched
	r.request(ctx, target, model.FetchHeadless, optional, func(ctx context.Context) response {
		started := time.Now()
		result, err := r.crawler.extractor.ExtractBrowser(ctx, target)
		out = fetched{method: model.FetchHeadless, result: result, ms: time.Since(started).Milliseconds()}
		if err != nil {
			out.err = err.Error()
			return out.response(false)
		}
		out.doc = result.Document
		if out.doc.StatusCode == 0 && out.doc.HTML == "" {
			out.doc = fetch.Document{}
			out.err = attemptError(result)
		} else if out.doc.StatusCode == 0 {
			out.doc.StatusCode = http.StatusOK
			out.doc.Verdict = nil
		}
		out.page = parse(out.doc.HTML)
		out.checked = challenge(out.doc, out.page)
		return out.response(out.checked.found)
	})
	return out
}

func (r *run) toggled(ctx context.Context, target string, optional bool) fetched {
	if skipped, ok := r.skipRender(); ok {
		return skipped
	}
	var out fetched
	r.request(ctx, target, model.FetchHeadless, optional, func(ctx context.Context) response {
		started := time.Now()
		doc, variants, err := r.crawler.toggler.Toggles(ctx, target, r.homeSession)
		out = fetched{method: model.FetchHeadless, doc: doc, variants: variants, ms: time.Since(started).Milliseconds()}
		if err != nil {
			out.err = err.Error()
			if doc.HTML == "" {
				out.doc = fetch.Document{}
			}
		}
		completeToggledDocument(&out.doc, target)
		out.page = parse(out.doc.HTML)
		out.checked = challenge(out.doc, out.page)
		return out.response(out.checked.found)
	})
	return out
}

func completeToggledDocument(doc *fetch.Document, target string) {
	if doc.HTML == "" {
		return
	}
	doc.Verdict = nil
	if doc.StatusCode == 0 {
		doc.StatusCode = http.StatusOK
	}
	if doc.Type == "" {
		doc.Type = fetch.ContentHTML
	}
	if doc.FinalURL == "" {
		doc.FinalURL = target
	}
}

func (r *run) skipRender() (fetched, bool) {
	if !r.crawler.options.NoRender {
		return fetched{}, false
	}
	r.site.RenderSkipped = true
	return fetched{method: model.FetchHeadless, err: "render skipped (PAGELODE_RENDER=never)"}, true
}

func plainDocument(result fetch.Result) fetch.Document {
	if result.Plain != nil {
		return *result.Plain
	}
	if result.Document.StatusCode != 0 {
		return result.Document
	}
	return fetch.Document{}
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
	return ""
}
