package llm

import (
	"regexp"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxCertSnippets = 2
	certSentenceMin = 60
)

var (
	certSentence  = regexp.MustCompile(`[^.!?]+[.!?]*`)
	certsDecision = decision{
		key:      keyCerts,
		question: "For each cert tag in the snippets, does the company itself say it holds, is certified or audited to, or complies with that standard? holds is false when the snippet is about a client, customer, supplier, partner or vendor, a product or software that was audited or meets the standard, a person's résumé or biography, a requirement placed on others, advice about the standard, or something the company only plans to obtain. A statement that the website or company complies with, follows, supports or processes personal data in line with GDPR or CCPA counts as holds, including in a privacy policy; a statement that only describes a person's rights under GDPR or CCPA, or that third-party tools or processors comply, does not. Return one entry per cert tag with a quote copied from a snippet that supports the answer.",
		budget:   400,
		gather:   certSnippets,
		schema:   certsSchema,
	}
)

func certsSchema(snippets []snippet) map[string]any {
	var names []string
	for _, entry := range snippets {
		if !slices.Contains(names, entry.tag) {
			names = append(names, entry.tag)
		}
	}
	item := object(map[string]any{
		"cert":  map[string]any{"type": "string", "enum": names},
		"holds": map[string]any{"type": "boolean"},
		"quote": map[string]any{"type": "string"},
	}, []string{"cert", "holds", "quote"})
	return map[string]any{"type": "array", "items": item}
}

func certSnippets(snapshot model.Snapshot, findings *detect.Findings) []snippet {
	finding, ok := findings.Get(keyCerts)
	if !ok {
		return nil
	}
	found, _ := finding.Value.([]string)
	perCert := map[string][]snippet{}
	pages := pagesFor(snapshot, map[string]int{model.PageProducts: 2, model.PageTrust: 2}, model.PageHome, model.PageAbout, model.PagePricing, model.PageProducts, model.PageTrust)
	for _, page := range pages {
		for _, line := range contentLines(cleanMarkdown(page.Markdown)) {
			addCertSentences(perCert, found, line, pageURL(page))
		}
	}
	var first, rest []snippet
	for _, name := range found {
		entries := perCert[name]
		if len(entries) > 0 {
			first = append(first, entries[0])
			rest = append(rest, entries[1:]...)
		}
	}
	return append(first, rest...)
}

func addCertSentences(perCert map[string][]snippet, found []string, line string, url string) {
	if len(detect.CertMentions(line)) == 0 {
		return
	}
	sentences := certSentence.FindAllString(line, -1)
	for index, sentence := range sentences {
		for _, name := range detect.CertMentions(sentence) {
			if !slices.Contains(found, name) || len(perCert[name]) >= maxCertSnippets {
				continue
			}
			text := strings.TrimSpace(sentence)
			if len(text) < certSentenceMin && index > 0 {
				text = strings.TrimSpace(sentences[index-1]) + " " + text
			}
			perCert[name] = append(perCert[name], snippet{url: url, text: text, tag: name})
		}
	}
}

func applyCerts(findings *detect.Findings, answers []certAnswer, input decisionInput) {
	finding, ok := findings.Get(keyCerts)
	if !ok {
		return
	}
	held, _ := finding.Value.([]string)
	asked := map[string]bool{}
	for _, entry := range input.snippets {
		asked[entry.tag] = true
	}
	removed := map[string]bool{}
	var confirmed []model.Proof
	for _, answer := range answers {
		proofs := input.bundle.verify(keyCerts, []string{answer.Quote})
		if !asked[answer.Cert] || len(proofs) == 0 {
			continue
		}
		if answer.Holds {
			confirmed = append(confirmed, proofs...)
		} else {
			removed[answer.Cert] = true
		}
	}
	if len(removed) == 0 {
		return
	}
	remaining := slices.DeleteFunc(slices.Clone(held), func(name string) bool { return removed[name] })
	if len(remaining) == 0 {
		findings.Remove(keyCerts)
		return
	}
	findings.Replace(detect.Finding{Attribute: keyCerts, Value: remaining, Confidence: model.ConfidenceMedium, Method: model.MethodLLM, Evidence: append(keptCertProofs(finding.Evidence, removed), confirmed...)})
}

func keptCertProofs(proofs []model.Proof, removed map[string]bool) []model.Proof {
	var kept []model.Proof
	for _, item := range proofs {
		mentions := detect.CertMentions(item.Matched + " " + item.Snippet)
		if len(mentions) > 0 && !slices.ContainsFunc(mentions, func(name string) bool { return !removed[name] }) {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}
