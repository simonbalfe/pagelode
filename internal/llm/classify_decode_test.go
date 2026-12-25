package llm

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/simonbalfe/pagelode/internal/detect"
)

func TestTitlesKeepOnlySourcedPeople(t *testing.T) {
	input := bundle{content: "Kurse für Hundeführer und Trainerinnen. Wir beraten Unternehmen.", home: "https://example.test/"}
	value, _ := json.Marshal([]titleItem{
		{Title: "dog handlers", Source: "Hundeführer"},
		{Title: "trainers", Source: "Trainerinnen"},
		{Title: "companies", Source: "Unternehmen"},
		{Title: "judges", Source: "Richter"},
		{Title: "customers", Source: "Kurse"},
	})
	result, err := decodeAttribute(detect.AttrICPTitles, attributeOutput{Value: value, Confidence: "high"}, input)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"dog handlers", "trainers"}; !reflect.DeepEqual(result.value, want) {
		t.Fatalf("titles = %v, want %v", result.value, want)
	}
	if len(result.evidence) != 2 || result.evidence[0].Matched != "Hundeführer" {
		t.Fatalf("evidence = %+v", result.evidence)
	}
	low, err := decodeAttribute(detect.AttrICPTitles, attributeOutput{Value: value, Confidence: "low"}, input)
	if err != nil {
		t.Fatal(err)
	}
	if titles, _ := low.value.([]string); len(titles) != 0 || len(low.evidence) != 0 {
		t.Fatalf("low confidence titles = %v", low.value)
	}
}

func TestAgencyIsNotAINative(t *testing.T) {
	native := decodedAttribute{value: true, confidence: "high"}
	for companyType, want := range map[string]any{"Agency": false, "Consulting": false, "Software & SaaS": true} {
		decoded := map[string]decodedAttribute{detect.AttrAINative: native, detect.AttrCompanyType: {value: companyType}}
		nativeNeedsProduct(decoded, &detect.Findings{})
		if got := decoded[detect.AttrAINative].value; got != want {
			t.Errorf("%s: is_ai_native = %v, want %v", companyType, got, want)
		}
	}
}
