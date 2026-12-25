package crawl

import (
	"fmt"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

type homeFetches struct {
	target            string
	plain             fetched
	plainHTML         bool
	plainPage         parsed
	plainChallenge    challengeResult
	deadStatus        bool
	markers           []string
	needRender        bool
	rendered          fetched
	renderedOK        bool
	renderedPage      parsed
	renderedChallenge challengeResult
	final             fetched
	finalPage         parsed
	finalChallenge    challengeResult
}

func (r *run) inspectPlain(target string, plain fetched) *homeFetches {
	page := plain.page
	home := &homeFetches{
		target:         target,
		plain:          plain,
		plainHTML:      plain.doc.Type == fetch.ContentHTML || plain.doc.Type == "",
		plainPage:      page,
		plainChallenge: plain.checked,
	}
	mount := emptyMount(page.doc)
	noscript := noscriptJS(page.doc)
	home.deadStatus = plain.doc.StatusCode >= 400 && !home.plainChallenge.found
	home.markers = renderMarkers(page.words, mount, noscript, home.plainChallenge)
	home.needRender = home.plainHTML && !home.deadStatus && len(home.markers) > 0
	if r.crawler.options.NoRender && !(mount != "" || noscript != "" || home.plainChallenge.found || page.words < 100) {
		home.needRender = false
	}
	return home
}

func renderMarkers(words int, mount, noscript string, plainChallenge challengeResult) []string {
	var markers []string
	if words < 300 {
		markers = append(markers, fmt.Sprintf("plain text %d words", words))
	}
	if mount != "" {
		markers = append(markers, "empty mount node "+mount)
	}
	if noscript != "" {
		markers = append(markers, "noscript warning \""+noscript+"\"")
	}
	if plainChallenge.found {
		markers = append(markers, "bot challenge: "+plainChallenge.detail)
	}
	return markers
}

func (h *homeFetches) chooseFinal() {
	h.final, h.finalPage, h.finalChallenge = h.plain, h.plainPage, h.plainChallenge
	if h.renderedOK && (!h.renderedChallenge.found || h.plainChallenge.found) {
		h.final, h.finalPage, h.finalChallenge = h.rendered, h.renderedPage, h.renderedChallenge
	}
}

func (h *homeFetches) docs() []fetch.Document {
	docs := []fetch.Document{h.plain.doc}
	if h.renderedOK {
		docs = append(docs, h.rendered.doc)
	}
	return docs
}

func (h *homeFetches) visitedURLs() []string {
	urls := append(append([]string{}, h.plain.doc.RedirectChain...), h.plain.doc.FinalURL)
	if h.renderedOK {
		urls = append(urls, h.rendered.doc.FinalURL)
	}
	return urls
}
