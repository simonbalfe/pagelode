package llm

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

func TestAwardAnswersNeedTheNameInAVerbatimQuote(t *testing.T) {
	snippets := []snippet{{url: "https://example.com/about", text: "Our recognition / 2024 Best Builder Award from the Ohio Home Guild"}}
	input := decisionInput{decision: awardsDecision, snippets: snippets, bundle: snippetBundle(snippets), snapshot: model.Snapshot{Site: model.Site{FinalDomain: "example.com"}}}
	findings := detect.NewFindings()
	findings.Set(detect.Finding{Attribute: keyAwards, Value: []string{"Best Builder Award 2024"}, Confidence: model.ConfidenceHigh, Method: model.MethodText})
	applyAwards(findings, []customerAnswer{
		{Name: "2024 Best Builder Award", Quote: "2024 Best Builder Award"},
		{Name: "Ohio Home Guild Award", Quote: "Our recognition"},
		{Name: "Golden Hammer 2023", Quote: "Golden Hammer 2023"},
		{Name: "Ohio Home Guild", Quote: "from the Ohio Home Guild"},
	}, input)
	finding, _ := findings.Get(keyAwards)
	got, _ := finding.Value.([]string)
	want := []string{"Best Builder Award 2024", "Ohio Home Guild"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("awards = %v, want %v", got, want)
	}
}

func TestAwardsThatAreNotTheCompanys(t *testing.T) {
	cases := []struct {
		text string
		skip bool
	}{
		{"UK Theatre Awards 2026 winner: the show we produced for our client Israela Efomi won best production", true},
		{"Our client's venue was ranked 56th best club in the world 2025", true},
		{"4th National Moot Court Competition 2023 won by our law students", true},
		{"Google Maps #1 ranking for your business in 90 days", true},
		{"We rank you on the first page of Google", true},
		{"2024 Best Builder Award from the Ohio Home Guild", false},
		{"Condé Nast Traveler 2025 Readers' Choice Awards, #14 top resort in New England", false},
		{"Named one of the Best Places to Work 2024 by the Business Journal", false},
	}
	for _, item := range cases {
		if got := notCompanyAward(item.text); got != item.skip {
			t.Errorf("notCompanyAward(%q) = %v, want %v", item.text, got, item.skip)
		}
	}
}
