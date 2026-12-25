package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var aiKeywords = []string{
	"ai",
	"artificial intelligence",
	"machine learning",
	"ml",
	"llm",
	"large language model",
	"generative ai",
	"genai",
	"gpt",
	"ai agent",
	"agentic",
	"copilot",
	"nlp",
	"computer vision",
	"neural",
	"predictive model",
	"ai-powered",
	"ai-driven",
}

var aiPatterns = func() map[string]*regexp.Regexp {
	patterns := make(map[string]*regexp.Regexp, len(aiKeywords))
	for _, keyword := range aiKeywords {
		patterns[keyword] = regexp.MustCompile(`\b` + strings.ReplaceAll(regexp.QuoteMeta(keyword), " ", `\s+`) + `\b`)
	}
	return patterns
}()

func MentionsAI(text string) bool {
	text = strings.ToLower(text)
	for _, keyword := range aiKeywords {
		if aiPatterns[keyword].MatchString(text) {
			return true
		}
	}
	return false
}

type AIScan struct {
	Counts map[string]int
	Total  int
	URLs   []string
}

func ScanAI(snapshot model.Snapshot) AIScan {
	scan := AIScan{Counts: map[string]int{}}
	seen := map[string]bool{}
	for _, page := range sitePages(snapshot, model.PageHome, model.PageProducts) {
		url := pageURL(page)
		if seen[url] || page.Markdown == "" {
			continue
		}
		seen[url] = true
		scan.URLs = append(scan.URLs, url)
		scan.count(markdownLink.ReplaceAllString(pageText(page), "$1"))
	}
	return scan
}

func (scan *AIScan) count(text string) {
	for _, keyword := range aiKeywords {
		if hits := len(aiPatterns[keyword].FindAllStringIndex(text, -1)); hits > 0 {
			scan.Counts[keyword] += hits
			scan.Total += hits
		}
	}
}

func detectAIPrefilter(snapshot model.Snapshot, findings *Findings) {
	scan := ScanAI(snapshot)
	if len(scan.URLs) == 0 || scan.Total > 0 {
		return
	}
	proofs := make([]model.Proof, len(scan.URLs))
	for i, url := range scan.URLs {
		proofs[i] = proof("ai.keyword_prefilter", url, "0 AI keyword hits", "")
	}
	for _, attribute := range []string{"is_ai_native", "is_ai_enabled"} {
		findings.Set(Finding{Attribute: attribute, Value: false, Confidence: model.ConfidenceHigh, Method: model.MethodText, Evidence: proofs})
	}
}

func deriveAIEnabled(findings *Findings) {
	if native, ok := findings.Get("is_ai_native"); ok && isTrue(native.Value) {
		setTrue(findings, "is_ai_enabled", native.Confidence, model.MethodDerived, native.Evidence...)
	}
}
