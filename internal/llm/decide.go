package llm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	keyBooking       = "has_booking_calendar"
	keyTestimonials  = "has_testimonials"
	keySubscriptions = "has_subscriptions"
	keyPricing       = "pricing"
	keyCerts         = "certs"
	keyCustomers     = detect.AttrCustomerNames

	decisionName = "snippet_decisions"
)

const decideSystem = `You decide facts about a company from short snippets taken from its own website. Answer only from the snippets; do not use outside knowledge.
Each section of the input holds the snippets for one question. Answer every question listed below and nothing else.
Every quote must be copied character for character from a single snippet, with no paraphrasing, no ellipses and no added punctuation. Use an empty quote only when there is nothing to quote.
A false answer is correct when the snippets do not clearly support the value.

Questions:
%s`

type flagAnswer struct {
	Answer bool   `json:"answer"`
	Quote  string `json:"quote"`
}

type certAnswer struct {
	Cert  string `json:"cert"`
	Holds bool   `json:"holds"`
	Quote string `json:"quote"`
}

type customerAnswer struct {
	Name  string `json:"name"`
	Quote string `json:"quote"`
}

type decisionOutput struct {
	Booking       *flagAnswer      `json:"has_booking_calendar"`
	Testimonials  *flagAnswer      `json:"has_testimonials"`
	Subscriptions *flagAnswer      `json:"has_subscriptions"`
	Pricing       *pricingOutput   `json:"pricing"`
	Certs         []certAnswer     `json:"certs"`
	Customers     []customerAnswer `json:"customer_names"`
	Awards        []customerAnswer `json:"awards"`
}

type decision struct {
	key      string
	question string
	budget   int
	gather   func(model.Snapshot, *detect.Findings) []snippet
	schema   func([]snippet) map[string]any
}

type decisionInput struct {
	decision
	snippets []snippet
	bundle   bundle
	snapshot model.Snapshot
}

var decisions = []decision{bookingDecision, testimonialsDecision, subscriptionsDecision, pricingDecision, certsDecision, customersDecision, awardsDecision}

func (c *Client) decide(ctx context.Context, snapshot model.Snapshot, findings *detect.Findings) error {
	inputs := decisionInputs(snapshot, findings)
	if len(inputs) == 0 {
		return nil
	}
	var output decisionOutput
	if err := c.complete(ctx, decisionPrompt(inputs), &output); err != nil {
		return err
	}
	return applyDecisions(findings, output, inputs)
}

func decisionInputs(snapshot model.Snapshot, findings *detect.Findings) []decisionInput {
	var inputs []decisionInput
	for _, entry := range decisions {
		snippets := fit(entry.gather(snapshot, findings), entry.budget)
		if len(snippets) == 0 {
			continue
		}
		inputs = append(inputs, decisionInput{decision: entry, snippets: snippets, bundle: snippetBundle(snippets), snapshot: snapshot})
	}
	return inputs
}

func decisionPrompt(inputs []decisionInput) prompt {
	var questions, user strings.Builder
	properties := map[string]any{}
	required := make([]string, 0, len(inputs))
	for _, input := range inputs {
		fmt.Fprintf(&questions, "- %s: %s\n", input.key, input.question)
		fmt.Fprintf(&user, "## %s\n%s\n", input.key, input.bundle.content)
		properties[input.key] = input.schema(input.snippets)
		required = append(required, input.key)
	}
	return prompt{name: decisionName, system: fmt.Sprintf(decideSystem, questions.String()), user: user.String(), schema: object(properties, required)}
}

func applyDecisions(findings *detect.Findings, output decisionOutput, inputs []decisionInput) error {
	var failures []error
	for _, input := range inputs {
		switch input.key {
		case keyBooking:
			applyFlag(findings, keyBooking, output.Booking, input.bundle, bookingClearable)
		case keyTestimonials:
			applyFlag(findings, keyTestimonials, output.Testimonials, input.bundle, testimonialClearable)
		case keySubscriptions:
			applyFlag(findings, keySubscriptions, output.Subscriptions, input.bundle, subscriptionClearable)
		case keyPricing:
			failures = append(failures, applyPricing(findings, output.Pricing, input.bundle))
		case keyCerts:
			applyCerts(findings, output.Certs, input)
		case keyCustomers:
			applyCustomers(findings, output.Customers, input)
		case keyAwards:
			applyAwards(findings, output.Awards, input)
		}
	}
	return errors.Join(failures...)
}

func flagSchema() func([]snippet) map[string]any {
	return func([]snippet) map[string]any {
		return object(map[string]any{"answer": map[string]any{"type": "boolean"}, "quote": map[string]any{"type": "string"}}, []string{"answer", "quote"})
	}
}

func clearable(findings *detect.Findings, attribute string, rules []string) bool {
	finding, ok := findings.Get(attribute)
	if !ok || len(finding.Evidence) == 0 {
		return false
	}
	return !slices.ContainsFunc(finding.Evidence, func(proof model.Proof) bool { return !slices.Contains(rules, proof.Rule) })
}

func flagGather(attribute string, rules []string, ruleSnippet func(model.Proof) snippet, fresh func(model.Snapshot) []snippet) func(model.Snapshot, *detect.Findings) []snippet {
	return func(snapshot model.Snapshot, findings *detect.Findings) []snippet {
		var snippets []snippet
		if findings.True(attribute) {
			if !clearable(findings, attribute, rules) {
				return nil
			}
			finding, _ := findings.Get(attribute)
			for _, proof := range finding.Evidence[:min(len(finding.Evidence), 2)] {
				snippets = append(snippets, ruleSnippet(proof))
			}
		}
		return append(snippets, fresh(snapshot)...)
	}
}

func applyFlag(findings *detect.Findings, attribute string, answer *flagAnswer, input bundle, rules []string) {
	if answer == nil {
		return
	}
	if !answer.Answer {
		if findings.True(attribute) && clearable(findings, attribute, rules) {
			findings.Remove(attribute)
		}
		return
	}
	if findings.True(attribute) {
		return
	}
	if proofs := input.verify(attribute, []string{answer.Quote}); len(proofs) > 0 {
		findings.Replace(detect.Finding{Attribute: attribute, Value: true, Confidence: model.ConfidenceMedium, Method: model.MethodLLM, Evidence: proofs})
	}
}
