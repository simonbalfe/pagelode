package crawl

import (
	"fmt"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

func (r *run) jsRendering(home *homeFetches) {
	switch {
	case !home.plainHTML || home.deadStatus:
		return
	case !home.needRender:
		r.site.HasJSRendering = new(false)
		r.addEvidence("has_js_rendering", model.ConfidenceHigh, model.Proof{URL: r.site.FinalURL, Snippet: fmt.Sprintf("plain fetch %d words, no empty mount node, noscript warning or challenge", home.plainPage.words), Rule: "js_rendering.no_render_needed"})
		return
	case !home.renderedOK || home.plainChallenge.found || home.renderedChallenge.found:
		return
	}
	plainWords, renderedWords := home.plainPage.words, home.renderedPage.words
	value := float64(plainWords) < 0.3*float64(renderedWords) || plainWords < 100 && renderedWords > 300
	snippet := fmt.Sprintf("plain %d words vs rendered %d words", plainWords, renderedWords)
	if len(home.markers) > 0 {
		snippet += "; markers: " + strings.Join(home.markers, ", ")
	}
	r.site.HasJSRendering = new(value)
	r.headless = r.headless || value
	r.addEvidence("has_js_rendering", model.ConfidenceHigh, model.Proof{URL: r.site.FinalURL, Snippet: snippet, Rule: "js_rendering.word_ratio", Matched: strings.Join(home.markers, ", ")})
}
