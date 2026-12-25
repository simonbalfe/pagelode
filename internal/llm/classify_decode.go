package llm

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

type decodedAttribute struct {
	value      any
	confidence model.Confidence
	evidence   []model.Proof
}

func decodeAttribute(attribute string, raw attributeOutput, input bundle) (decodedAttribute, error) {
	result := decodedAttribute{}
	switch raw.Confidence {
	case "low", "medium", "high":
		result.confidence = model.Confidence(raw.Confidence)
	default:
		return result, fmt.Errorf("llm: %s has unknown confidence %q", attribute, raw.Confidence)
	}
	if len(raw.Value) == 0 {
		return result, fmt.Errorf("llm: %s missing value", attribute)
	}
	var positive bool
	var err error
	switch attribute {
	case detect.AttrBusinessModel:
		positive, err = decodeNullableEnum(attribute, BusinessModels, raw, &result)
	case detect.AttrCompanyType:
		positive, err = decodeNullableEnum(attribute, CompanyTypes, raw, &result)
	case detect.AttrIndustries, detect.AttrICPDepts, detect.AttrICPRegions:
		positive, err = decodeList(attribute, raw, &result)
	case detect.AttrICPTitles:
		if result.confidence == model.ConfidenceLow {
			result.value = []string{}
			return result, nil
		}
		return result, decodeTitles(raw, input, &result)
	default:
		positive, err = decodeBool(attribute, raw, &result)
	}
	if err != nil {
		return result, err
	}
	attachEvidence(attribute, &result, raw.EvidenceQuotes, positive, input)
	return result, nil
}

func decodeNullableEnum(attribute string, allowed []string, raw attributeOutput, result *decodedAttribute) (bool, error) {
	var value *string
	if err := json.Unmarshal(raw.Value, &value); err != nil {
		return false, fmt.Errorf("llm: %s value: %w", attribute, err)
	}
	positive := false
	if value != nil {
		if !slices.Contains(allowed, *value) {
			return false, fmt.Errorf("llm: %s has unknown value %q", attribute, *value)
		}
		result.value = *value
		positive = true
	}
	return positive, nil
}

func decodeList(attribute string, raw attributeOutput, result *decodedAttribute) (bool, error) {
	var values []string
	if err := json.Unmarshal(raw.Value, &values); err != nil || values == nil {
		return false, fmt.Errorf("llm: %s value is not a list", attribute)
	}
	allowed := map[string][]string{
		detect.AttrIndustries: Industries,
		detect.AttrICPDepts:   Departments,
		detect.AttrICPRegions: Regions,
	}[attribute]
	list, err := enumValues(attribute, values, allowed)
	if err != nil {
		return false, err
	}
	result.value = list
	return len(list) > 0, nil
}

type titleItem struct {
	Title  string `json:"title"`
	Source string `json:"source"`
}

var organisationTitle = regexp.MustCompile(`(?i)\b(?:business|businesses|compan(?:y|ies)|enterprises?|organi[sz]ations?|firms?|institutions?|agencies|startups?|brands?|nonprofits?|not-for-profits?|charities|corporations?|smes?)$|^(?:customers|clients|consumers|users|people|partners|members|everyone|you|the public)$`)

func decodeTitles(raw attributeOutput, input bundle, result *decodedAttribute) error {
	var items []titleItem
	if err := json.Unmarshal(raw.Value, &items); err != nil || items == nil {
		return fmt.Errorf("llm: %s value is not a list", detect.AttrICPTitles)
	}
	titles := []string{}
	seen := map[string]bool{}
	for _, item := range items {
		title := strings.TrimSpace(item.Title)
		key := strings.ToLower(title)
		if title == "" || seen[key] || len(titles) == maxICPTitles || organisationTitle.MatchString(title) {
			continue
		}
		proof, ok := input.source(detect.AttrICPTitles, item.Source)
		if !ok {
			continue
		}
		seen[key] = true
		titles = append(titles, title)
		result.evidence = append(result.evidence, proof)
	}
	result.value = titles
	return nil
}

func decodeBool(attribute string, raw attributeOutput, result *decodedAttribute) (bool, error) {
	var value bool
	if err := json.Unmarshal(raw.Value, &value); err != nil {
		return false, fmt.Errorf("llm: %s value is not a boolean", attribute)
	}
	result.value = value
	return value, nil
}

func attachEvidence(attribute string, result *decodedAttribute, quotes []string, positive bool, input bundle) {
	result.evidence = input.verify(attribute, quotes)
	if len(result.evidence) > 0 || (!positive && len(quotes) == 0) {
		return
	}
	result.confidence = model.ConfidenceLow
	if positive {
		result.evidence = input.unverified(attribute, quotes)
	}
}

func enumValues(attribute string, values []string, allowed []string) ([]string, error) {
	list := []string{}
	for _, value := range values {
		if !slices.Contains(allowed, value) {
			return nil, fmt.Errorf("llm: %s has unknown value %q", attribute, value)
		}
		if !slices.Contains(list, value) {
			list = append(list, value)
		}
	}
	return list, nil
}
