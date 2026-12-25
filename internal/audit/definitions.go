package audit

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/detect"
)

const (
	RoutePage  = "page"
	RouteCode  = "code"
	RouteDNS   = "dns"
	RouteState = "state"

	vocabularyObserved = "observed"
	matchContains      = "contains"
)

var routes = []string{RoutePage, RouteCode, RouteDNS, RouteState}

//go:embed definitions.json
var definitionsFile []byte

type Definition struct {
	Attribute     string      `json:"attribute"`
	Version       int         `json:"version"`
	Route         string      `json:"route"`
	Question      string      `json:"question"`
	Vocabulary    string      `json:"vocabulary,omitempty"`
	Allowed       []string    `json:"allowed,omitempty"`
	Match         string      `json:"match,omitempty"`
	Tolerance     float64     `json:"tolerance,omitempty"`
	QuoteOptional bool        `json:"quote_optional,omitempty"`
	Kind          detect.Kind `json:"-"`
}

type Definitions struct {
	DeepLinkHints []string     `json:"deep_link_hints"`
	Attributes    []Definition `json:"attributes"`
}

func LoadDefinitions() (Definitions, error) {
	var definitions Definitions
	if err := json.Unmarshal(definitionsFile, &definitions); err != nil {
		return Definitions{}, fmt.Errorf("audit: definitions: %w", err)
	}
	if err := definitions.bindKinds(detect.Attributes); err != nil {
		return Definitions{}, err
	}
	return definitions, nil
}

func (d Definitions) bindKinds(attributes []detect.Attribute) error {
	kinds := map[string]detect.Kind{}
	for _, attribute := range attributes {
		kinds[attribute.Name] = attribute.Kind
	}
	var problems []string
	seen := map[string]bool{}
	for index, definition := range d.Attributes {
		kind, known := kinds[definition.Attribute]
		switch {
		case !known:
			problems = append(problems, definition.Attribute+" is not in detect.Attributes")
		case seen[definition.Attribute]:
			problems = append(problems, definition.Attribute+" is defined twice")
		case !slices.Contains(routes, definition.Route):
			problems = append(problems, definition.Attribute+" has unknown route "+definition.Route)
		}
		seen[definition.Attribute] = true
		d.Attributes[index].Kind = kind
	}
	for _, attribute := range attributes {
		if !seen[attribute.Name] {
			problems = append(problems, attribute.Name+" has no definition")
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("audit: definitions: %s", strings.Join(problems, "; "))
	}
	return nil
}

func (d Definitions) only(names []string) (Definitions, error) {
	if len(names) == 0 {
		return d, nil
	}
	named := d.byName()
	kept := Definitions{DeepLinkHints: d.DeepLinkHints}
	for _, name := range names {
		definition, ok := named[name]
		if !ok {
			return Definitions{}, fmt.Errorf("audit: --only: unknown attribute %q", name)
		}
		kept.Attributes = append(kept.Attributes, definition)
	}
	return kept, nil
}

func (d Definitions) planned(plan Plan) Definitions {
	kept := Definitions{DeepLinkHints: d.DeepLinkHints}
	for _, definition := range d.Attributes {
		if _, ok := plan.Versions[definition.Attribute]; ok {
			kept.Attributes = append(kept.Attributes, definition)
		}
	}
	return kept
}

func (d Definitions) byName() map[string]Definition {
	named := make(map[string]Definition, len(d.Attributes))
	for _, definition := range d.Attributes {
		named[definition.Attribute] = definition
	}
	return named
}
