package detect

import (
	"context"
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
)

type Detector func(model.Snapshot, *Findings)

type Classifier interface {
	Classify(context.Context, model.Snapshot, *Findings) error
}

type Result struct {
	Row      map[string]any
	Evidence []model.Evidence
}

const (
	AttrBusinessModel = "business_model"
	AttrAINative      = "is_ai_native"
	AttrAIEnabled     = "is_ai_enabled"
	AttrIndustries    = "industries_of_customers"
	AttrCompanyType   = "company_type"
	AttrICPDepts      = "icp_departments"
	AttrICPTitles     = "icp_titles"
	AttrICPRegions    = "icp_regions"
	AttrMainlyCrypto  = "is_mainly_crypto"
)

var ClassifiedAttributes = []string{AttrBusinessModel, AttrAINative, AttrAIEnabled, AttrIndustries, AttrCompanyType, AttrICPDepts, AttrICPTitles, AttrICPRegions, AttrMainlyCrypto}

func Run(ctx context.Context, snapshot model.Snapshot, classifier Classifier, now time.Time) (Result, error) {
	snapshot = scopeHostedLinks(snapshot)
	findings := NewFindings()
	for _, detector := range Detectors {
		detector(snapshot, findings)
	}
	classifyErr := classify(ctx, snapshot, classifier, findings)
	derive(snapshot, findings)
	return assemble(snapshot, findings, now), classifyErr
}

func classify(ctx context.Context, snapshot model.Snapshot, classifier Classifier, findings *Findings) error {
	if classifier == nil {
		findings.unknownAll("llm_not_run", ClassifiedAttributes...)
		return nil
	}
	err := classifier.Classify(ctx, snapshot, findings)
	if err != nil {
		findings.unknownAll("llm_error", ClassifiedAttributes...)
	}
	return err
}
