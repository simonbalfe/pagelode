package fetch

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

type Kind string

const (
	Accept      Kind = "accept"
	NeedsRender Kind = "needs_render"
	Blocked     Kind = "blocked"
	Retryable   Kind = "retryable"
	Dead        Kind = "dead"
)

type Verdict struct {
	Kind        Kind
	Reason      string
	Vendor      string
	RenderScore int
	VisibleText int
	ClientApp   bool
}

var (
	patterns           = MustLoadSignatures()
	javascriptRequired = regexp.MustCompile(`(?i)enable javascript|javascript (?:is )?(?:required|disabled|turned off)|requires javascript|need(?:s)? javascript|turn on javascript|javascript to (?:run|view|use)|activate javascript|javascript must be enabled|without javascript`)
	domMutation        = textmatch.MustCompile(`(?i)(?:appendChild|replaceChildren|insertAdjacentHTML|createElement|document\.write)\s*\(`)
	streamedAppData    = textmatch.MustCompile(`self\.__next_f|window\.__NUXT__`)
)

func NoscriptRequiresJS(text string) string {
	return javascriptRequired.FindString(text)
}

func matchesText(pattern textmatch.Pattern, text string) bool {
	return pattern.MatchString(text, textmatch.Fold(text))
}

const clientAppSelector = "#__NEXT_DATA__,#__NUXT_DATA__,[data-reactroot],[data-react-root],#__next,#__nuxt,#root,#app,react-app,react-partial,astro-island,[ng-version]"

func (document Document) Classification() Verdict {
	if document.Verdict != nil {
		return *document.Verdict
	}
	return Classify(document)
}

func Classify(document Document) Verdict {
	verdict := classify(document)
	if verdict.Kind == Blocked && verdict.Vendor == "" {
		verdict.Vendor = DetectAntiBot(document)
	}
	return verdict
}

func classify(document Document) Verdict {
	if document.StatusCode == 404 || document.StatusCode == 410 {
		return Verdict{Kind: Dead, Reason: fmt.Sprintf("HTTP %d", document.StatusCode)}
	}
	if reason, vendor, ok := challengeSignal(document); ok {
		return Verdict{Kind: Blocked, Reason: reason, Vendor: vendor}
	}
	if document.Type != ContentHTML {
		if document.StatusCode >= 500 {
			return Verdict{Kind: Retryable, Reason: fmt.Sprintf("HTTP %d", document.StatusCode)}
		}
		return Verdict{Kind: Accept, Reason: "non-HTML response"}
	}

	html := document.HTML
	scanned := first(html, 500_000)
	foldedScan := textmatch.Fold(scanned)
	for _, candidate := range patterns.Blocks {
		if candidate.Matches(scanned, foldedScan) {
			return Verdict{Kind: Blocked, Reason: candidate.Label, Vendor: candidate.Vendor}
		}
	}
	if document.StatusCode == 401 || document.StatusCode == 403 || document.StatusCode == 429 || document.StatusCode == 503 || document.StatusCode >= 520 && document.StatusCode <= 530 {
		return Verdict{Kind: Blocked, Reason: fmt.Sprintf("HTTP %d with HTML content", document.StatusCode)}
	}
	if document.StatusCode >= 500 {
		return Verdict{Kind: Retryable, Reason: fmt.Sprintf("HTTP %d", document.StatusCode)}
	}
	if document.StatusCode >= 400 {
		return Verdict{Kind: Retryable, Reason: fmt.Sprintf("HTTP %d", document.StatusCode)}
	}
	if strings.TrimSpace(html) == "" {
		return Verdict{Kind: NeedsRender, Reason: "empty HTML response", RenderScore: 10}
	}

	parsed, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return Verdict{Kind: Retryable, Reason: "invalid HTML"}
	}
	body := parsed.Find("body").First()
	if body.Length() == 0 {
		return Verdict{Kind: NeedsRender, Reason: "HTML has no body", RenderScore: 10}
	}

	visibleTree := body.Clone()
	visibleTree.Find("script,style,noscript,svg,template").Remove()
	visible := normalizedText(visibleTree.Text())
	visibleLength := len([]rune(visible))
	signalText := first(html, 30_000)
	if visibleLength < 2_500 {
		foldedSignal := textmatch.Fold(signalText)
		for _, candidate := range patterns.ShortBlocks {
			if candidate.Matches(signalText, foldedSignal) {
				return Verdict{Kind: Blocked, Reason: candidate.Label, Vendor: candidate.Vendor, VisibleText: visibleLength}
			}
		}
	}
	if document.Provider == ProviderPatchright {
		if reason, ok := deadTitle(document, parsed); ok {
			return Verdict{Kind: Dead, Reason: reason, VisibleText: visibleLength}
		}
		return Verdict{Kind: Accept, Reason: "rendered HTML", VisibleText: visibleLength}
	}

	score := 0
	reasons := make([]string, 0, 4)
	if NoscriptRequiresJS(parsed.Find("noscript").Text()) != "" {
		score += 10
		reasons = append(reasons, "noscript requires JavaScript")
	}
	if parsed.Find("#__NEXT_DATA__,#__NUXT_DATA__,[data-reactroot],[data-react-root]").Length() > 0 && visibleLength < 1_000 {
		score += 10
		reasons = append(reasons, "hydration marker with little visible content")
	}
	if emptyApplicationRoot(parsed) && visibleLength < 500 {
		score += 10
		reasons = append(reasons, "empty application root")
	}
	scriptCount := parsed.Find("script[src]").Length()
	if scriptCount >= 4 && visibleLength < 500 {
		score += 6
		reasons = append(reasons, fmt.Sprintf("%d scripts with little visible content", scriptCount))
	}
	if visibleLength < 500 && matchesText(domMutation, parsed.Find("script:not([src])").Text()) {
		score += 5
		reasons = append(reasons, "inline DOM mutation")
	}
	semanticCount := parsed.Find("p,h1,h2,h3,h4,h5,h6,article,section,li,td,pre").Length()
	if semanticCount == 0 && scriptCount > 0 {
		score += 5
		reasons = append(reasons, "script shell has no semantic content")
	}
	if visibleLength < 50 {
		score += 5
		reasons = append(reasons, "minimal visible text")
	}

	if score >= 10 {
		return Verdict{Kind: NeedsRender, Reason: strings.Join(reasons, "; "), RenderScore: score, VisibleText: visibleLength}
	}
	if reason, ok := deadTitle(document, parsed); ok {
		return Verdict{Kind: Dead, Reason: reason, RenderScore: score, VisibleText: visibleLength}
	}
	clientApp := parsed.Find(clientAppSelector).Length() > 0 || matchesText(streamedAppData, parsed.Find("script:not([src])").Text())
	return Verdict{Kind: Accept, Reason: "usable HTML", RenderScore: score, VisibleText: visibleLength, ClientApp: clientApp}
}

func deadTitle(document Document, parsed *goquery.Document) (string, bool) {
	title := document.Title
	if title == "" {
		title = normalizedText(parsed.Find("title").First().Text())
	}
	for _, candidate := range patterns.DeadTitles {
		if candidate.Value.MatchString(title) {
			return candidate.Label, true
		}
	}
	return "", false
}

func challengeSignal(document Document) (string, string, bool) {
	if document.Challenge != nil {
		return fmt.Sprintf("%s challenge remained after browser settling", document.Challenge.Vendor), string(document.Challenge.Vendor), true
	}
	for _, header := range patterns.ChallengeHeaders {
		if strings.Contains(strings.ToLower(HeaderValue(document.Headers, header.Name)), header.Value) {
			return header.Label, header.Vendor, true
		}
	}
	for _, marker := range patterns.ChallengeURLs {
		if strings.Contains(document.FinalURL, marker) {
			return "challenge URL " + marker, "", true
		}
	}
	return "", "", false
}

func HeaderValue(headers map[string]string, name string) string {
	value, _ := headerLookup(headers, name)
	return value
}

func emptyApplicationRoot(document *goquery.Document) bool {
	empty := false
	document.Find("#app,#root,#__next,#__nuxt").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		copy := selection.Clone()
		copy.Find("script,style,noscript,svg,template").Remove()
		if normalizedText(copy.Text()) == "" {
			empty = true
			return false
		}
		return true
	})
	return empty
}

func normalizedText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func first(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
