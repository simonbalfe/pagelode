package crawl

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

const maxSignalProofs = 5

type signal struct {
	vendor  string
	detail  string
	rule    string
	matched string
}

type finding struct {
	vendor string
	proofs []model.Proof
}

func (f *finding) add(vendor string, proof model.Proof) {
	if f.vendor == "" {
		f.vendor = vendor
	}
	f.proofs = appendProof(f.proofs, proof)
}

func (f *finding) addSignals(topic, url string, signals []signal) {
	for _, candidate := range signals {
		f.add(candidate.vendor, model.Proof{URL: url, Snippet: candidate.vendor + " " + candidate.detail, Rule: topic + "." + candidate.rule, Matched: candidate.matched})
	}
}

func (f *finding) capped() []model.Proof {
	if len(f.proofs) > maxSignalProofs {
		return f.proofs[:maxSignalProofs]
	}
	return f.proofs
}

func evidence(attribute string, confidence model.Confidence, proofs []model.Proof) model.Evidence {
	return model.Evidence{Attribute: attribute, Confidence: confidence, Method: model.MethodCode, Evidence: proofs}
}

func (r *run) addEvidence(attribute string, confidence model.Confidence, proofs ...model.Proof) {
	r.site.Evidence = append(r.site.Evidence, evidence(attribute, confidence, proofs))
}

func appendProof(proofs []model.Proof, proof model.Proof) []model.Proof {
	for _, existing := range proofs {
		if existing == proof {
			return proofs
		}
	}
	return append(proofs, proof)
}

func excerpt(text string, index, radius int) string {
	start, end := max(index-radius, 0), min(index+radius, len(text))
	return strings.ToValidUTF8(collapse(text[start:end]), "")
}
