package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	planFile       = "plan.json"
	maxVocabulary  = 60
	vocabularyRest = "other"
)

type PlanSite struct {
	CompanyID  string   `json:"company_id"`
	CrawlID    string   `json:"crawl_id"`
	Website    string   `json:"website"`
	Random     bool     `json:"random,omitempty"`
	State      bool     `json:"state,omitempty"`
	Flagged    []string `json:"flagged,omitempty"`
	Attributes []string `json:"attributes"`
}

type Plan struct {
	Seed            int64               `json:"seed"`
	Random          int                 `json:"random"`
	Flagged         int                 `json:"flagged"`
	State           int                 `json:"state"`
	Models          []string            `json:"models"`
	DetectorVersion string              `json:"detector_version"`
	GitCommit       string              `json:"git_commit,omitempty"`
	GitDirty        bool                `json:"git_dirty,omitempty"`
	JudgeSystem     string              `json:"judge_system,omitempty"`
	DeepPages       int                 `json:"deep_pages,omitempty"`
	PickModel       string              `json:"pick_model,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
	Versions        map[string]int      `json:"definition_versions"`
	Vocabulary      map[string][]string `json:"vocabulary"`
	NotRun          []string            `json:"not_run"`
	Sites           []PlanSite          `json:"sites"`
}

type sampleSource struct {
	rows     []map[string]any
	websites map[string]string
}

func loadSampleSource(crawl string, detected string) (sampleSource, error) {
	source := sampleSource{websites: map[string]string{}}
	err := store.ScanTable(crawl, store.SitesFile, func(line []byte) error {
		var site model.Site
		if err := json.Unmarshal(line, &site); err != nil {
			return fmt.Errorf("audit: site row: %w", err)
		}
		source.websites[site.CompanyID] = site.Website
		return nil
	})
	if err != nil {
		return source, err
	}
	source.rows, err = loadRows(detected)
	return source, err
}

func loadRows(detected string) ([]map[string]any, error) {
	var rows []map[string]any
	err := store.ScanTable(detected, store.AttributesFile, func(line []byte) error {
		var row map[string]any
		if err := json.Unmarshal(line, &row); err != nil {
			return fmt.Errorf("audit: attribute row: %w", err)
		}
		rows = append(rows, row)
		return nil
	})
	return rows, err
}

func buildPlan(options RunOptions, definitions Definitions, source sampleSource) (Plan, error) {
	if len(source.rows) == 0 {
		return Plan{}, errors.New("audit: detection output has no rows")
	}
	plan := Plan{
		Seed: options.Seed, Random: options.Random, Flagged: options.Flagged, State: options.State,
		Models: options.Models, CreatedAt: time.Now().UTC(), Versions: map[string]int{},
		DetectorVersion: text(source.rows[0]["detector_version"]),
		Vocabulary:      vocabularies(definitions, source.rows),
		NotRun:          attributesNeverAnswered(definitions, source.rows),
	}
	plan.GitCommit, plan.GitDirty = buildRevision()
	plan.JudgeSystem = judgeSystem
	plan.DeepPages, plan.PickModel = options.DeepPages, options.PickModel
	for _, definition := range definitions.Attributes {
		plan.Versions[definition.Attribute] = definition.Version
	}
	sites := newSiteSampler(options, definitions, source, plan.NotRun)
	sites.sampleRandom()
	sites.sampleState()
	sites.sampleFlagged()
	plan.Sites = sites.result()
	return plan, nil
}

type siteSampler struct {
	options     RunOptions
	definitions Definitions
	source      sampleSource
	skipped     map[string]bool
	random      *rand.Rand
	sites       map[string]*PlanSite
}

func newSiteSampler(options RunOptions, definitions Definitions, source sampleSource, notRun []string) *siteSampler {
	skipped := map[string]bool{}
	for _, attribute := range notRun {
		skipped[attribute] = true
	}
	return &siteSampler{
		options: options, definitions: definitions, source: source, skipped: skipped,
		random: rand.New(rand.NewPCG(uint64(options.Seed), 0)), sites: map[string]*PlanSite{},
	}
}

func (s *siteSampler) shuffled(keep func(map[string]any) bool) []map[string]any {
	var kept []map[string]any
	for _, row := range s.source.rows {
		if keep(row) {
			kept = append(kept, row)
		}
	}
	s.random.Shuffle(len(kept), func(i, j int) { kept[i], kept[j] = kept[j], kept[i] })
	return kept
}

func (s *siteSampler) site(row map[string]any) *PlanSite {
	id := text(row["company_id"])
	if existing, ok := s.sites[id]; ok {
		return existing
	}
	created := &PlanSite{CompanyID: id, CrawlID: text(row["crawl_id"]), Website: s.source.websites[id]}
	s.sites[id] = created
	return created
}

func (s *siteSampler) sampleRandom() {
	rows := s.shuffled(detectedRow)
	for _, row := range rows[:min(s.options.Random, len(rows))] {
		site := s.site(row)
		site.Random = true
		for _, definition := range s.definitions.Attributes {
			if definition.Route != RouteState && !s.skipped[definition.Attribute] {
				site.add(definition.Attribute)
			}
		}
	}
}

func (s *siteSampler) sampleState() {
	rows := s.shuffled(func(map[string]any) bool { return true })
	for _, row := range rows[:min(s.options.State, len(rows))] {
		site := s.site(row)
		site.State = true
		for _, definition := range s.definitions.Attributes {
			if definition.Route == RouteState {
				site.add(definition.Attribute)
			}
		}
	}
}

func (s *siteSampler) sampleFlagged() {
	for _, definition := range s.definitions.Attributes {
		if s.skipped[definition.Attribute] {
			continue
		}
		fired := func(row map[string]any) bool {
			if definition.Route != RouteState && !detectedRow(row) {
				return false
			}
			return len(detectorItems(definition, row[definition.Attribute])) > 0
		}
		wanted := s.options.Flagged
		if definition.Route != RouteState {
			wanted -= s.firedAmongRandom(fired)
		}
		rows := s.shuffled(func(row map[string]any) bool {
			return fired(row) && (definition.Route == RouteState || !s.isRandom(row))
		})
		for _, row := range rows[:min(max(wanted, 0), len(rows))] {
			site := s.site(row)
			site.Flagged = append(site.Flagged, definition.Attribute)
			site.add(definition.Attribute)
		}
	}
}

func (s *siteSampler) isRandom(row map[string]any) bool {
	site, ok := s.sites[text(row["company_id"])]
	return ok && site.Random
}

func (s *siteSampler) firedAmongRandom(fired func(map[string]any) bool) int {
	count := 0
	for _, row := range s.source.rows {
		if s.isRandom(row) && fired(row) {
			count++
		}
	}
	return count
}

func (s *siteSampler) result() []PlanSite {
	sites := make([]PlanSite, 0, len(s.sites))
	for _, site := range s.sites {
		sites = append(sites, *site)
	}
	slices.SortFunc(sites, func(a, b PlanSite) int {
		if a.CompanyID < b.CompanyID {
			return -1
		}
		if a.CompanyID > b.CompanyID {
			return 1
		}
		return 0
	})
	return sites
}

func (p *PlanSite) add(attribute string) {
	if !slices.Contains(p.Attributes, attribute) {
		p.Attributes = append(p.Attributes, attribute)
	}
}

func detectedRow(row map[string]any) bool {
	status := text(row["crawl_status"])
	return status == "" || status == string(model.StatusDetected)
}

func attributesNeverAnswered(definitions Definitions, rows []map[string]any) []string {
	var never []string
	for _, definition := range definitions.Attributes {
		answered := false
		for _, row := range rows {
			if row[definition.Attribute] != nil {
				answered = true
				break
			}
		}
		if !answered {
			never = append(never, definition.Attribute)
		}
	}
	return never
}

func vocabularies(definitions Definitions, rows []map[string]any) map[string][]string {
	result := map[string][]string{}
	for _, definition := range definitions.Attributes {
		if len(definition.Allowed) > 0 {
			result[definition.Attribute] = definition.Allowed
			continue
		}
		if definition.Vocabulary == vocabularyObserved {
			result[definition.Attribute] = observedValues(definition, rows)
		}
	}
	return result
}

func observedValues(definition Definition, rows []map[string]any) []string {
	counts := map[string]int{}
	for _, row := range rows {
		for _, value := range rawItems(row[definition.Attribute]) {
			counts[value]++
		}
	}
	values := make([]string, 0, len(counts))
	for value := range counts {
		values = append(values, value)
	}
	slices.SortFunc(values, func(a, b string) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		if a < b {
			return -1
		}
		return 1
	})
	values = values[:min(len(values), maxVocabulary)]
	if definition.Kind == detect.Text && !slices.Contains(values, vocabularyRest) {
		values = append(values, vocabularyRest)
	}
	return values
}

func readPlan(run string) (Plan, error) {
	var plan Plan
	raw, err := os.ReadFile(filepath.Join(run, planFile))
	if err != nil {
		return plan, fmt.Errorf("audit: plan: %w", err)
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		return plan, fmt.Errorf("audit: plan: %w", err)
	}
	return plan, nil
}

func writeJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("audit: encode %s: %w", path, err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("audit: write %s: %w", path, err)
	}
	return nil
}
