package audit

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/detect"
)

func TestContainsMatchIgnoresWordOrderAndFiller(t *testing.T) {
	definition := Definition{Kind: detect.List, Match: matchContains}
	cases := []struct {
		a, b string
		want bool
	}{
		{"hire vets medallion 2024", "2024 hire vets medallion award", true},
		{"best places to work 2023", "2023 best places to work", true},
		{"inc. 5000", "inc 5000 2022", true},
		{"2024", "2024 hire vets medallion award", false},
		{"award", "best places to work award", false},
		{"great place to work", "best places to work", false},
	}
	for _, c := range cases {
		if got := itemsMatch(definition, c.a, c.b); got != c.want {
			t.Errorf("itemsMatch(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestObservedVocabularyMapsUnknownValuesToOther(t *testing.T) {
	definition := Definition{Kind: detect.Text, Vocabulary: vocabularyObserved}
	got := withinVocabulary(definition, []string{"Greenhouse", "Lever", "other"}, []string{"teamtailor", "lever"})
	if len(got) != 2 || got[0] != vocabularyRest || got[1] != "lever" {
		t.Errorf("withinVocabulary = %v, want [other lever]", got)
	}
	plain := Definition{Kind: detect.Text}
	if got := withinVocabulary(plain, []string{"lever"}, []string{"teamtailor"}); got[0] != "teamtailor" {
		t.Errorf("non-observed definition changed: %v", got)
	}
}
