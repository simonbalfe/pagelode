package audit

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	resultsFile   = "results.jsonl"
	goldFile      = "gold.jsonl"
	scorecardFile = "scorecard.json"
	reportFile    = "report.md"

	outcomeCorrect       = "correct"
	outcomeFalsePositive = "false_positive"
	outcomeRuleMiss      = "rule_miss"
	outcomeCrawlMiss     = "crawl_miss"
	outcomeUnanswered    = "unanswered"
	outcomeDispute       = "judge_dispute"
	outcomeNoEvidence    = "no_evidence"
	outcomeIncomplete    = "incomplete"

	healthWorking = "working"
	healthMild    = "mildly_working"
	healthBroken  = "broken"
	healthUnknown = "untested"
	healthNotRun  = "not_run"

	workingPrecision = 0.8
	mildPrecision    = 0.6
	minScored        = 10
	wilsonZ          = 1.96
)

type Result struct {
	CompanyID string            `json:"company_id"`
	Website   string            `json:"website"`
	Attribute string            `json:"attribute"`
	Route     string            `json:"route"`
	Random    bool              `json:"random"`
	Detector  any               `json:"detector"`
	Decision  Decision          `json:"decision"`
	Tally     Tally             `json:"tally"`
	Outcomes  []string          `json:"outcomes"`
	Rules     []string          `json:"rules,omitempty"`
	Judges    map[string]Answer `json:"judges,omitempty"`
}

type GoldRow struct {
	CompanyID string   `json:"company_id"`
	Attribute string   `json:"attribute"`
	Version   int      `json:"definition_version"`
	Random    bool     `json:"random"`
	Source    string   `json:"source"`
	Gold      []string `json:"gold"`
	Disputed  []string `json:"disputed,omitempty"`
	Baseline  any      `json:"baseline"`
}

type Interval struct {
	Value float64 `json:"value"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	N     int     `json:"n"`
}

type SignalScore struct {
	Attribute string         `json:"attribute"`
	Route     string         `json:"route"`
	Health    string         `json:"health"`
	Precision *Interval      `json:"precision,omitempty"`
	Recall    *Interval      `json:"recall,omitempty"`
	Tally     Tally          `json:"tally"`
	Outcomes  map[string]int `json:"outcomes"`
}

type RuleScore struct {
	Attribute string `json:"attribute"`
	Rule      string `json:"rule"`
	TP        int    `json:"tp"`
	FP        int    `json:"fp"`
}

type ModelStats struct {
	Model            string  `json:"model"`
	Calls            int     `json:"calls"`
	Failed           int     `json:"failed"`
	Cost             float64 `json:"cost_usd"`
	UnverifiedQuotes int     `json:"unverified_quotes"`
	Quotes           int     `json:"quotes"`
}

type Scorecard struct {
	DetectorVersion string        `json:"detector_version"`
	Sites           int           `json:"sites"`
	CostUSD         float64       `json:"cost_usd"`
	PickCostUSD     float64       `json:"pick_cost_usd,omitempty"`
	Models          []ModelStats  `json:"models"`
	Signals         []SignalScore `json:"signals"`
	Rules           []RuleScore   `json:"rules"`
}

func Score(run string) error {
	definitions, err := LoadDefinitions()
	if err != nil {
		return err
	}
	plan, err := readPlan(run)
	if err != nil {
		return err
	}
	definitions = definitions.planned(plan)
	judgments, err := readJudgments(run)
	if err != nil {
		return err
	}
	rows, err := loadRows(filepath.Join(run, corpusDetect))
	if err != nil {
		return err
	}
	rules, err := loadRules(filepath.Join(run, corpusDetect), plan)
	if err != nil {
		return err
	}
	results := buildResults(definitions, plan, judgments, rows, rules)
	card := buildScorecard(definitions, plan, judgments, results)
	card.PickCostUSD = pickSpend(run)
	card.CostUSD += card.PickCostUSD
	if err := writeLines(filepath.Join(run, resultsFile), results); err != nil {
		return err
	}
	if err := writeLines(filepath.Join(run, goldFile), goldRows(results, plan)); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(run, scorecardFile), card); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(run, reportFile), []byte(renderReport(card, plan)), 0o644); err != nil {
		return fmt.Errorf("audit: report: %w", err)
	}
	return nil
}

func loadRules(detected string, plan Plan) (map[string][]string, error) {
	wanted := map[string]bool{}
	for _, site := range plan.Sites {
		wanted[site.CompanyID] = true
	}
	rules := map[string][]string{}
	err := store.ScanTable(detected, store.EvidenceFile, func(line []byte) error {
		var evidence model.Evidence
		if err := json.Unmarshal(line, &evidence); err != nil {
			return fmt.Errorf("audit: evidence row: %w", err)
		}
		if !wanted[evidence.CompanyID] {
			return nil
		}
		key := evidence.CompanyID + "\x00" + evidence.Attribute
		for _, proof := range evidence.Evidence {
			if proof.Rule != "" && !slices.Contains(rules[key], proof.Rule) {
				rules[key] = append(rules[key], proof.Rule)
			}
		}
		return nil
	})
	return rules, err
}

func buildResults(definitions Definitions, plan Plan, judgments []Judgment, rows []map[string]any, rules map[string][]string) []Result {
	named := definitions.byName()
	byCompany := map[string]map[string]any{}
	for _, row := range rows {
		byCompany[text(row["company_id"])] = row
	}
	latest := map[string]Judgment{}
	for _, judgment := range judgments {
		if judgment.Error == "" {
			latest[judgment.key()] = judgment
		}
	}
	var results []Result
	for _, site := range plan.Sites {
		for _, attribute := range site.Attributes {
			definition := named[attribute]
			judges := map[string]Answer{}
			var answers []Answer
			for _, name := range plan.Models {
				judgment := latest[Judgment{CompanyID: site.CompanyID, Route: definition.Route, Model: name}.key()]
				if answer, ok := judgment.Answers[attribute]; ok {
					judges[name] = answer
					answers = append(answers, answer)
				}
			}
			decision := decide(definition, answers)
			value := byCompany[site.CompanyID][attribute]
			results = append(results, Result{
				CompanyID: site.CompanyID, Website: site.Website, Attribute: attribute, Route: definition.Route,
				Random: resultRandom(site, definition), Detector: value, Decision: decision,
				Tally:    compareItems(definition, detectorItems(definition, value), decision),
				Outcomes: outcomes(definition, value, decision, answers),
				Rules:    rules[site.CompanyID+"\x00"+attribute], Judges: judges,
			})
		}
	}
	return results
}

func resultRandom(site PlanSite, definition Definition) bool {
	if definition.Route == RouteState {
		return site.State
	}
	return site.Random
}

func outcomes(definition Definition, value any, decision Decision, answers []Answer) []string {
	switch decision.Status {
	case statusIncomplete:
		return []string{outcomeIncomplete}
	case statusNoEvidence:
		return []string{outcomeNoEvidence}
	case statusDisputed:
		return []string{outcomeDispute}
	}
	tally := compareItems(definition, detectorItems(definition, value), decision)
	var found []string
	if tally.FP > 0 {
		found = append(found, outcomeFalsePositive)
	}
	if tally.FN > 0 {
		found = append(found, missOutcome(value, answers))
	}
	if len(decision.Disputed) > 0 && tally.TP+tally.FP+tally.FN == 0 {
		found = append(found, outcomeDispute)
	}
	if len(found) == 0 {
		found = append(found, outcomeCorrect)
	}
	return found
}

func missOutcome(value any, answers []Answer) string {
	if value == nil {
		return outcomeUnanswered
	}
	for _, answer := range answers {
		if !slices.Contains(answer.Sources, sectionDeep) {
			return outcomeRuleMiss
		}
		if len(answer.Sources) > 1 {
			return outcomeRuleMiss
		}
	}
	return outcomeCrawlMiss
}

func goldRows(results []Result, plan Plan) []GoldRow {
	var rows []GoldRow
	for _, result := range results {
		if result.Decision.Status != statusAgreed {
			continue
		}
		rows = append(rows, GoldRow{
			CompanyID: result.CompanyID, Attribute: result.Attribute, Version: plan.Versions[result.Attribute], Random: result.Random,
			Source: result.Decision.Source, Gold: result.Decision.Gold, Disputed: result.Decision.Disputed, Baseline: result.Detector,
		})
	}
	return rows
}

func writeLines[T any](path string, rows []T) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("audit: write %s: %w", path, err)
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	for _, row := range rows {
		if err := encoder.Encode(row); err != nil {
			return fmt.Errorf("audit: write %s: %w", path, err)
		}
	}
	return nil
}

func wilson(hits int, total int) *Interval {
	if total == 0 {
		return nil
	}
	n, p := float64(total), float64(hits)/float64(total)
	z2 := wilsonZ * wilsonZ
	denominator := 1 + z2/n
	centre := (p + z2/(2*n)) / denominator
	margin := wilsonZ * math.Sqrt(p*(1-p)/n+z2/(4*n*n)) / denominator
	return &Interval{Value: p, Low: math.Max(0, centre-margin), High: math.Min(1, centre+margin), N: total}
}

func buildScorecard(definitions Definitions, plan Plan, judgments []Judgment, results []Result) Scorecard {
	card := Scorecard{DetectorVersion: plan.DetectorVersion, Sites: len(plan.Sites)}
	card.Models = modelStats(plan, judgments)
	for _, stats := range card.Models {
		card.CostUSD += stats.Cost
	}
	notRun := map[string]bool{}
	for _, attribute := range plan.NotRun {
		notRun[attribute] = true
	}
	for _, definition := range definitions.Attributes {
		card.Signals = append(card.Signals, signalScore(definition, results, notRun[definition.Attribute]))
	}
	card.Rules = ruleScores(results)
	return card
}

func modelStats(plan Plan, judgments []Judgment) []ModelStats {
	stats := make([]ModelStats, 0, len(plan.Models))
	for _, name := range plan.Models {
		entry := ModelStats{Model: name}
		for _, judgment := range judgments {
			if judgment.Model != name {
				continue
			}
			entry.Calls++
			entry.Cost += judgment.Cost
			if judgment.Error != "" {
				entry.Failed++
			}
			for _, answer := range judgment.Answers {
				entry.Quotes += len(answer.Quotes)
				entry.UnverifiedQuotes += len(answer.Quotes) - len(answer.Verified)
			}
		}
		stats = append(stats, entry)
	}
	return stats
}

func signalScore(definition Definition, results []Result, notRun bool) SignalScore {
	score := SignalScore{Attribute: definition.Attribute, Route: definition.Route, Outcomes: map[string]int{}}
	recallFN, recallTP := 0, 0
	for _, result := range results {
		if result.Attribute != definition.Attribute {
			continue
		}
		score.Tally.TP += result.Tally.TP
		score.Tally.FP += result.Tally.FP
		score.Tally.TN += result.Tally.TN
		if result.Random {
			score.Tally.FN += result.Tally.FN
			recallFN += result.Tally.FN
			recallTP += result.Tally.TP
		}
		for _, outcome := range result.Outcomes {
			score.Outcomes[outcome]++
		}
	}
	score.Precision = wilson(score.Tally.TP, score.Tally.TP+score.Tally.FP)
	score.Recall = wilson(recallTP, recallTP+recallFN)
	score.Health = health(score, notRun)
	return score
}

func health(score SignalScore, notRun bool) string {
	if notRun {
		return healthNotRun
	}
	if score.Precision == nil || score.Precision.N < minScored {
		return healthUnknown
	}
	switch {
	case score.Precision.Value < mildPrecision:
		return healthBroken
	case score.Precision.Value < workingPrecision:
		return healthMild
	}
	return healthWorking
}

func ruleScores(results []Result) []RuleScore {
	scores := map[string]*RuleScore{}
	for _, result := range results {
		if result.Decision.Status != statusAgreed || result.Tally.TP+result.Tally.FP == 0 {
			continue
		}
		for _, rule := range result.Rules {
			key := result.Attribute + "\x00" + rule
			if scores[key] == nil {
				scores[key] = &RuleScore{Attribute: result.Attribute, Rule: rule}
			}
			scores[key].TP += result.Tally.TP
			scores[key].FP += result.Tally.FP
		}
	}
	rules := make([]RuleScore, 0, len(scores))
	for _, score := range scores {
		rules = append(rules, *score)
	}
	slices.SortFunc(rules, func(a, b RuleScore) int {
		if a.FP != b.FP {
			return b.FP - a.FP
		}
		return strings.Compare(a.Rule, b.Rule)
	})
	return rules
}

func percent(interval *Interval) string {
	if interval == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.0f%% (%.0f-%.0f, n=%d)", interval.Value*100, interval.Low*100, interval.High*100, interval.N)
}

func renderReport(card Scorecard, plan Plan) string {
	var report strings.Builder
	fmt.Fprintf(&report, "# Signal audit\n\n- Detector: `%s`\n- Sites: %d\n- Seed: %d\n- Cost: $%.2f\n\n", card.DetectorVersion, card.Sites, plan.Seed, card.CostUSD)
	report.WriteString("## Judges\n\n| Model | Calls | Failed | Cost | Quotes | Unverified |\n|---|---|---|---|---|---|\n")
	for _, stats := range card.Models {
		fmt.Fprintf(&report, "| `%s` | %d | %d | $%.2f | %d | %d |\n", stats.Model, stats.Calls, stats.Failed, stats.Cost, stats.Quotes, stats.UnverifiedQuotes)
	}
	report.WriteString("\n## Signals\n\n| Signal | Route | Health | Precision | Recall | FP | Rule miss | Crawl miss | Unanswered | Disputes | No evidence |\n|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, score := range card.Signals {
		fmt.Fprintf(&report, "| `%s` | %s | %s | %s | %s | %d | %d | %d | %d | %d | %d |\n", score.Attribute, score.Route, score.Health, percent(score.Precision), percent(score.Recall), score.Tally.FP, score.Outcomes[outcomeRuleMiss], score.Outcomes[outcomeCrawlMiss], score.Outcomes[outcomeUnanswered], score.Outcomes[outcomeDispute], score.Outcomes[outcomeNoEvidence])
	}
	report.WriteString("\n## Rules with false positives\n\n| Signal | Rule | Correct | False positive |\n|---|---|---|---|\n")
	for _, rule := range card.Rules {
		if rule.FP > 0 {
			fmt.Fprintf(&report, "| `%s` | `%s` | %d | %d |\n", rule.Attribute, rule.Rule, rule.TP, rule.FP)
		}
	}
	return report.String()
}
