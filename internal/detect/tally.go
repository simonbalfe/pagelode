package detect

import (
	"sort"

	"github.com/simonbalfe/pagelode/internal/model"
)

type tally struct {
	confidence model.Confidence
	method     model.Method
	proofs     []model.Proof
	value      string
}

func (t *tally) add(confidence model.Confidence, method model.Method, evidence model.Proof) bool {
	if confidence == "" {
		return false
	}
	better := confidence.Rank() > t.confidence.Rank() || (confidence == t.confidence && method.Rank() > t.method.Rank())
	if better {
		t.confidence, t.method, t.proofs = confidence, method, []model.Proof{evidence}
		return true
	}
	if confidence == t.confidence && method == t.method && len(t.proofs) < 5 {
		for _, existing := range t.proofs {
			if existing == evidence {
				return false
			}
		}
		t.proofs = append(t.proofs, evidence)
	}
	return false
}

func (t *tally) found() bool {
	return t.confidence != ""
}

func (t *tally) set(findings *Findings, attribute string) {
	if !t.found() {
		return
	}
	findings.Set(Finding{Attribute: attribute, Value: true, Confidence: t.confidence, Method: t.method, Evidence: t.proofs})
}

func (t *tally) setText(findings *Findings, attribute string) {
	if !t.found() || t.value == "" {
		return
	}
	findings.Set(Finding{Attribute: attribute, Value: t.value, Confidence: t.confidence, Method: t.method, Evidence: t.proofs})
}

type listTally struct {
	confidence model.Confidence
	method     model.Method
	values     map[string]bool
	proofs     []model.Proof
}

func (l *listTally) add(value string, confidence model.Confidence, method model.Method, evidence model.Proof) {
	if value == "" {
		return
	}
	if l.values == nil {
		l.values = map[string]bool{}
	}
	if confidence.Rank() > l.confidence.Rank() || (confidence == l.confidence && method.Rank() > l.method.Rank()) {
		l.confidence, l.method = confidence, method
	}
	if !l.values[value] {
		l.values[value] = true
		if len(l.proofs) < 10 {
			l.proofs = append(l.proofs, evidence)
		}
	}
}

func (l *listTally) list() []string {
	values := make([]string, 0, len(l.values))
	for value := range l.values {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
}

func (l *listTally) set(findings *Findings, attribute string) {
	if len(l.values) == 0 {
		return
	}
	findings.Set(Finding{Attribute: attribute, Value: l.list(), Confidence: l.confidence, Method: l.method, Evidence: l.proofs})
}
