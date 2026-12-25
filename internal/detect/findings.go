package detect

import "github.com/simonbalfe/pagelode/internal/model"

type Finding struct {
	Attribute  string
	Value      any
	Confidence model.Confidence
	Method     model.Method
	Evidence   []model.Proof
}

type Findings struct {
	values  map[string]Finding
	unknown map[string]string
}

func NewFindings() *Findings {
	return &Findings{values: map[string]Finding{}, unknown: map[string]string{}}
}

func (f *Findings) Set(finding Finding) {
	current, ok := f.values[finding.Attribute]
	if ok && !replaces(current, finding) {
		if sameList(current.Value, finding.Value) {
			current.Evidence = append(current.Evidence, finding.Evidence...)
			f.values[finding.Attribute] = current
		}
		return
	}
	delete(f.unknown, finding.Attribute)
	f.values[finding.Attribute] = finding
}

func (f *Findings) Replace(finding Finding) {
	delete(f.unknown, finding.Attribute)
	f.values[finding.Attribute] = finding
}

func replaces(current Finding, next Finding) bool {
	if current.Confidence == model.ConfidenceHigh && next.Method.Rank() < current.Method.Rank() {
		return false
	}
	if next.Confidence.Rank() != current.Confidence.Rank() {
		return next.Confidence.Rank() > current.Confidence.Rank()
	}
	if next.Method.Rank() != current.Method.Rank() {
		return next.Method.Rank() > current.Method.Rank()
	}
	return isTrue(next.Value) && !isTrue(current.Value)
}

func sameList(a any, b any) bool {
	_, aList := a.([]string)
	_, bList := b.([]string)
	return aList && bList
}

func isTrue(value any) bool {
	v, ok := value.(bool)
	return ok && v
}

func (f *Findings) Unknown(attribute string, reason string) {
	if _, ok := f.values[attribute]; ok {
		return
	}
	f.unknown[attribute] = reason
}

func (f *Findings) unknownAll(reason string, attributes ...string) {
	for _, attribute := range attributes {
		f.Unknown(attribute, reason)
	}
}

func (f *Findings) Get(attribute string) (Finding, bool) {
	finding, ok := f.values[attribute]
	return finding, ok
}

func (f *Findings) True(attribute string) bool {
	finding, ok := f.values[attribute]
	return ok && isTrue(finding.Value)
}

func setTrue(findings *Findings, attribute string, confidence model.Confidence, method model.Method, proofs ...model.Proof) {
	findings.Set(Finding{Attribute: attribute, Value: true, Confidence: confidence, Method: method, Evidence: proofs})
}
