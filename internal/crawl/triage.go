package crawl

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/model"
)

func (r *run) triage(ctx context.Context) bool {
	if !r.resolve(ctx) {
		return false
	}
	target, plain, ok := r.reachHome(ctx)
	if !ok {
		return false
	}
	home := r.inspectPlain(target, plain)
	if home.needRender && !r.renderHome(ctx, home) {
		return false
	}
	home.chooseFinal()
	r.headless = home.plainChallenge.found && home.renderedOK && !home.renderedChallenge.found
	r.recordFinalURL(home)
	r.jsRendering(home)
	r.antibot(home)
	r.cloudflare(home)
	parked := r.parked(home)
	state, stateDetail := r.placeholder(home, parked)
	r.addHomePage(home)
	if r.stopAfterTriage(home, parked) {
		return false
	}
	return r.markLive(home, state, stateDetail)
}

func (r *run) resolve(ctx context.Context) bool {
	resolver := r.crawler.resolver
	if resolver == nil {
		return true
	}
	r.lookupMail(ctx, resolver)
	record, err := resolver.Check(ctx, r.host)
	if errors.Is(err, fetch.ErrHostNotFound) {
		record, err = resolver.Check(ctx, hostname(candidates(r.host)[1]))
	}
	if errors.Is(err, fetch.ErrHostNotFound) {
		r.markDead("dns: host not found", "live.dns_nxdomain", "DNS NXDOMAIN")
		return false
	}
	if err != nil {
		return true
	}
	r.site.NameServers = record.NameServers
	r.site.Addresses = record.Addresses
	if len(record.Addresses) > 0 {
		r.hostKey = record.Addresses[0]
	}
	return true
}

func (r *run) reachHome(ctx context.Context) (string, fetched, bool) {
	var failures []string
	for _, candidate := range candidates(r.host) {
		plain := r.plain(ctx, candidate, false)
		if ctx.Err() != nil {
			return "", plain, false
		}
		if plain.ok() {
			return candidate, plain, true
		}
		failures = append(failures, candidate+": "+plain.err)
	}
	joined := strings.Join(failures, "; ")
	r.markDead(joined, "live.no_response", "no response on any variant: "+joined)
	return "", fetched{}, false
}

func (r *run) markDead(lastError, rule, snippet string) {
	r.site.IsLive = new(false)
	r.site.LastError = lastError
	r.site.CrawlStatus = model.StatusDead
	r.addEvidence("is_live", model.ConfidenceHigh, model.Proof{URL: "https://" + r.host, Snippet: snippet, Rule: rule, Matched: lastError})
}

func (r *run) renderHome(ctx context.Context, home *homeFetches) bool {
	home.rendered = r.rendered(ctx, home.target, false)
	if ctx.Err() != nil {
		return false
	}
	home.renderedOK = home.rendered.ok() && home.rendered.doc.HTML != ""
	if home.renderedOK {
		home.renderedPage = home.rendered.page
		home.renderedChallenge = home.rendered.checked
	}
	return true
}

func (r *run) recordFinalURL(home *homeFetches) {
	finalURL := home.final.doc.FinalURL
	if finalURL == "" {
		finalURL = home.target
	}
	r.homeURL = finalURL
	r.origin = origin(finalURL)
	r.homeSession = home.final.doc.Session
	r.site.HTTPStatus = home.final.doc.StatusCode
	r.site.FinalURL = finalURL
	r.site.FinalDomain = strings.TrimPrefix(hostname(finalURL), "www.")
	r.site.RedirectType = redirectType(r.host, finalURL)
	r.addEvidence("redirect_type", model.ConfidenceHigh, model.Proof{URL: finalURL, Snippet: fmt.Sprintf("requested %s, final %s (%s)", r.host, finalURL, r.site.RedirectType), Rule: "redirect.final_url", Matched: finalURL})
}

func (r *run) placeholder(home *homeFetches, parked bool) (string, string) {
	state, detail := "", ""
	if !home.finalChallenge.found && !parked {
		state, detail = placeholderState(home.finalPage)
	}
	r.site.IsPlaceholder = state != ""
	return state, detail
}

func (r *run) addHomePage(home *homeFetches) {
	page := r.buildPage(model.PageHome, home.target, home.final)
	page.page.RedirectChain = home.plain.doc.RedirectChain
	if home.final.doc.HTML != home.plain.doc.HTML && home.plainHTML {
		page.page.RawHTML = home.plain.doc.HTML
	}
	r.pages = append(r.pages, page.page)
	r.homePage = page
}

func (r *run) stopAfterTriage(home *homeFetches, parked bool) bool {
	finalURL := r.site.FinalURL
	switch {
	case home.finalChallenge.found:
		r.site.Blocked = true
		r.site.CrawlStatus = model.StatusBlocked
		return true
	case parked:
		r.site.IsLive = new(false)
		r.addEvidence("is_live", model.ConfidenceHigh, model.Proof{URL: finalURL, Snippet: "state=parked", Rule: "live.parked"})
		r.site.CrawlStatus = model.StatusParked
		return true
	case linkInBioHost(finalURL):
		r.site.IsLive = new(false)
		r.addEvidence("is_live", model.ConfidenceHigh, model.Proof{URL: finalURL, Snippet: "state=redirected_unrelated: link-in-bio page, not a company site", Rule: "live.link_in_bio", Matched: hostname(finalURL)})
		r.site.CrawlStatus = model.StatusRedirectedUnrelated
		return true
	case r.site.RedirectType == model.RedirectOtherDomain:
		if related, reason := relatedRedirect(r.host, finalURL, home.finalPage); !related {
			r.site.IsLive = new(false)
			r.addEvidence("is_live", model.ConfidenceMedium, model.Proof{URL: finalURL, Snippet: "state=redirected_unrelated: " + reason, Rule: "live.redirected_unrelated", Matched: hostname(finalURL)})
			r.site.CrawlStatus = model.StatusRedirectedUnrelated
			return true
		}
	}
	return false
}

func (r *run) markLive(home *homeFetches, state, stateDetail string) bool {
	live, rule, matched, snippet := liveness(home, state, stateDetail)
	r.site.IsLive = new(live)
	r.addEvidence("is_live", model.ConfidenceHigh, model.Proof{URL: r.site.FinalURL, Snippet: snippet, Rule: rule, Matched: matched})
	if !live {
		r.site.CrawlStatus = model.StatusDead
	}
	return live
}

func liveness(home *homeFetches, state, stateDetail string) (bool, string, string, string) {
	status := home.final.doc.StatusCode
	words := home.finalPage.words
	switch {
	case state != "":
		return false, "live.state_" + state, stateDetail, "state=" + state + ": " + stateDetail
	case status < 200 || status >= 300:
		return false, "live.http_status", fmt.Sprintf("HTTP %d", status), fmt.Sprintf("state=error: final HTTP %d without a bot challenge", status)
	case !home.plainHTML && !home.renderedOK:
		return false, "live.non_html", string(home.plain.doc.Type), fmt.Sprintf("state=error: non-HTML home page (%s)", home.plain.doc.Type)
	case words < 50:
		return false, "live.thin_text", "", fmt.Sprintf("state=error: rendered text %d words (< 50)", words)
	}
	return true, "live.status", fmt.Sprintf("HTTP %d", status), fmt.Sprintf("HTTP %d, %d words", status, words)
}
