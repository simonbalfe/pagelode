package crawl

import (
	"context"
	"fmt"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/model"
)

type built struct {
	page   model.Page
	parsed parsed
	ok     bool
}

func (r *run) fetchPage(ctx context.Context, target, pageType string, optional bool) fetched {
	if pageType == model.PagePricing {
		return r.fetchPricing(ctx, target, optional)
	}
	if r.headless {
		if f := r.rendered(ctx, target, optional); f.ok() {
			return f
		}
		return r.plain(ctx, target, optional)
	}
	f := r.plain(ctx, target, optional)
	if !f.ok() && f.result.Outcome == fetch.OutcomeNeedsBrowser {
		if h := r.rendered(ctx, target, optional); h.ok() {
			return h
		}
		return f
	}
	if !f.ok() || f.doc.Type != fetch.ContentHTML || f.doc.StatusCode >= 400 || len(f.doc.HTML) > maxHTMLBytes {
		return f
	}
	words := f.page.words
	if words >= 100 || r.crawler.options.NoRender && words >= 30 {
		return f
	}
	if h := r.rendered(ctx, target, optional); h.ok() && h.doc.HTML != "" && !h.checked.found {
		h.raw = f.doc.HTML
		return h
	}
	return f
}

func (r *run) buildPage(pageType, requested string, f fetched) built {
	page := fetchedPage(pageType, requested, f)
	if !f.ok() {
		if page.Error == "" {
			page.Error = "fetch failed"
		}
		return built{page: page}
	}
	if page.FinalURL == "" {
		page.FinalURL = requested
	}
	if reason := unusableContent(f.doc); reason != "" {
		page.Error = reason
		return built{page: page}
	}
	p := f.page
	r.fillContent(&page, f, p)
	return built{page: page, parsed: p, ok: page.Error == "" && f.doc.StatusCode >= 200 && f.doc.StatusCode < 300}
}

func fetchedPage(pageType, requested string, f fetched) model.Page {
	return model.Page{
		PageType:        pageType,
		PageTypes:       []string{pageType},
		RequestedURL:    requested,
		FinalURL:        f.doc.FinalURL,
		HTTPStatus:      f.doc.StatusCode,
		FetchMethod:     f.method,
		FetchMS:         f.ms,
		ResponseHeaders: f.doc.Headers,
		Cookies:         cookieNames(f.doc),
		Error:           f.err,
		FetchedAt:       time.Now().UTC(),
		Variants:        f.variants,
	}
}

func unusableContent(doc fetch.Document) string {
	if doc.Type != "" && doc.Type != fetch.ContentHTML {
		return fmt.Sprintf("skipped non-HTML content (%s)", doc.Type)
	}
	if len(doc.HTML) > maxHTMLBytes {
		return fmt.Sprintf("HTML exceeds %d bytes", maxHTMLBytes)
	}
	return ""
}

func (r *run) fillContent(page *model.Page, f fetched, p parsed) {
	page.HTML = f.doc.HTML
	page.RawHTML = f.raw
	page.Title = f.doc.Title
	if page.Title == "" {
		page.Title = p.title
	}
	page.MetaDescription = metaDescription(p.doc)
	page.Markdown = markdown(p.doc, page.FinalURL)
	page.ScriptHosts = thirdPartyHosts(p.doc, page.FinalURL, r.site.FinalDomain)
	page.WordCount = p.words
	page.ContentHash = contentHash(p.text)
	page.Language = detectLanguage(p)
}
