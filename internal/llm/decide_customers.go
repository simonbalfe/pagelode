package llm

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxCustomerAnswers = 40
	maxCustomerPages   = 40
	listSeparator      = " / "
	maxNameLine        = 120
)

var (
	customersDecision = decision{
		key:      keyCustomers,
		question: "Each snippet is one of: a logo alt text, logo file name or case study title written as 'section heading: raw text'; or a chunk of the text of a client, customer or case study page, where short lines are joined with ' / ' so a list stays together. Return one entry per customer organisation the company names as its own customer or client, at most 40. name is the organisation's readable name: words separated by spaces with normal casing, no domain suffix and no legal suffix (Ltd, LLC, Inc, GmbH, S.r.l.), so 'fortevillageresort.com' becomes 'Forte Village Resort' and 'RegioneSardegna' becomes 'Regione Sardegna'. Skip the company itself and its own products or brands; tools, software and vendors it uses or resells; partners, integrators, investors, press, awards and certification bodies; people's names alone; and generic words. quote is the text copied from the single snippet that names the customer. Return an empty list when no snippet names a real customer.",
		budget:   9000,
		gather:   customerSnippets,
		schema:   customersSchema,
	}
)

func customersSchema([]snippet) map[string]any {
	item := object(map[string]any{
		"name":  map[string]any{"type": "string"},
		"quote": map[string]any{"type": "string"},
	}, []string{"name", "quote"})
	return map[string]any{"type": "array", "items": item}
}

func customerSnippets(snapshot model.Snapshot, findings *detect.Findings) []snippet {
	var snippets []snippet
	if finding, ok := findings.Get(keyCustomers); ok {
		for _, proof := range finding.Evidence {
			snippets = append(snippets, snippet{url: proof.URL, text: proof.Snippet})
		}
	}
	pages := customerPages(snapshot)
	for _, short := range []bool{true, false} {
		for _, page := range pages {
			for _, chunk := range pageChunks(page, short) {
				snippets = append(snippets, snippet{url: pageURL(page), text: chunk})
			}
		}
	}
	return snippets
}

func customerPages(snapshot model.Snapshot) []model.Page {
	var pages []model.Page
	for _, page := range snapshot.Pages {
		if usable(page) && detect.CustomerPage(page) {
			pages = append(pages, page)
		}
	}
	return pages[:min(len(pages), maxCustomerPages)]
}

func pageChunks(page model.Page, short bool) []string {
	var chunks []string
	for _, line := range contentLines(bodyMarkdown(page)) {
		if utf8.RuneCountInString(line) <= maxNameLine != short {
			continue
		}
		chunks = appendLine(chunks, line)
	}
	return chunks
}

func appendLine(chunks []string, line string) []string {
	for len(line) > maxSnippetChars {
		piece := truncate(line, maxSnippetChars)
		chunks = append(chunks, piece)
		line = strings.TrimSpace(line[len(piece):])
	}
	if line == "" {
		return chunks
	}
	if last := len(chunks) - 1; last >= 0 && len(chunks[last])+len(listSeparator)+len(line) <= maxSnippetChars {
		chunks[last] += listSeparator + line
		return chunks
	}
	return append(chunks, line)
}

func applyCustomers(findings *detect.Findings, answers []customerAnswer, input decisionInput) {
	if len(answers) == 0 {
		findings.Remove(keyCustomers)
		return
	}
	var names []string
	var proofs []model.Proof
	seen := map[string]bool{}
	for _, answer := range answers {
		name := collapse(answer.Name)
		key := strings.ToLower(name)
		verified := verifiedCustomer(input, name, answer.Quote)
		if name == "" || seen[key] || len(verified) == 0 || detect.OwnName(input.snapshot, name) {
			continue
		}
		seen[key] = true
		names = append(names, name)
		proofs = append(proofs, verified...)
		if len(names) == maxCustomerAnswers {
			break
		}
	}
	if len(names) == 0 {
		return
	}
	findings.Replace(detect.Finding{Attribute: keyCustomers, Value: names, Confidence: model.ConfidenceHigh, Method: model.MethodLLM, Evidence: proofs})
}

func verifiedCustomer(input decisionInput, name string, quote string) []model.Proof {
	wanted := letterDigits(name)
	quoted := collapse(quote)
	if wanted == "" || quoted == "" {
		return nil
	}
	for _, entry := range input.snippets {
		text := collapse(entry.text)
		if strings.Contains(text, quoted) && strings.Contains(letterDigits(text), wanted) {
			return input.bundle.verify(keyCustomers, []string{quoted})
		}
	}
	return nil
}

func letterDigits(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}
