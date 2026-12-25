package audit

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
)

type CheckOptions struct {
	Run     string
	Detect  string
	MaxDrop float64
	Strict  bool
}

type signalCheck struct {
	baseline, current Tally
	stale             int
}

var ErrRegression = errors.New("audit: signals regressed")

func Check(options CheckOptions, stdout io.Writer) error {
	definitions, err := LoadDefinitions()
	if err != nil {
		return err
	}
	gold, err := readGold(options.Run)
	if err != nil {
		return err
	}
	rows, err := loadRows(options.Detect)
	if err != nil {
		return err
	}
	byCompany := map[string]map[string]any{}
	for _, row := range rows {
		byCompany[text(row["company_id"])] = row
	}
	named := definitions.byName()
	vocabulary := map[string][]string{}
	if plan, err := readPlan(options.Run); err == nil {
		vocabulary = plan.Vocabulary
	}
	checks := map[string]*signalCheck{}
	for _, row := range gold {
		definition, known := named[row.Attribute]
		if !known {
			continue
		}
		if checks[row.Attribute] == nil {
			checks[row.Attribute] = &signalCheck{}
		}
		if row.Version != definition.Version {
			checks[row.Attribute].stale++
			continue
		}
		current, ok := byCompany[row.CompanyID]
		if !ok {
			continue
		}
		decision := Decision{Status: statusAgreed, Gold: row.Gold, Disputed: row.Disputed}
		allowed := vocabulary[row.Attribute]
		addTally(&checks[row.Attribute].baseline, compareItems(definition, withinVocabulary(definition, allowed, detectorItems(definition, row.Baseline)), decision), row.Random)
		addTally(&checks[row.Attribute].current, compareItems(definition, withinVocabulary(definition, allowed, detectorItems(definition, current[row.Attribute])), decision), row.Random)
	}
	regressed := reportChecks(checks, options.MaxDrop, stdout)
	if regressed > 0 && options.Strict {
		return fmt.Errorf("%w: %d", ErrRegression, regressed)
	}
	return nil
}

func addTally(total *Tally, tally Tally, random bool) {
	total.TP += tally.TP
	total.FP += tally.FP
	total.TN += tally.TN
	if random {
		total.FN += tally.FN
	}
}

func rate(hits int, total int) float64 {
	if total == 0 {
		return -1
	}
	return float64(hits) / float64(total)
}

func reportChecks(checks map[string]*signalCheck, maxDrop float64, stdout io.Writer) int {
	names := make([]string, 0, len(checks))
	for name := range checks {
		names = append(names, name)
	}
	slices.Sort(names)
	regressed := 0
	fmt.Fprintf(stdout, "%-42s %-16s %-16s %-6s %s\n", "signal", "precision", "recall", "stale", "verdict")
	for _, name := range names {
		check := checks[name]
		beforeP, afterP := rate(check.baseline.TP, check.baseline.TP+check.baseline.FP), rate(check.current.TP, check.current.TP+check.current.FP)
		beforeR, afterR := rate(check.baseline.TP, check.baseline.TP+check.baseline.FN), rate(check.current.TP, check.current.TP+check.current.FN)
		verdict := "ok"
		if dropped(beforeP, afterP, check.baseline.TP+check.baseline.FP, maxDrop) || dropped(beforeR, afterR, check.baseline.TP+check.baseline.FN, maxDrop) {
			verdict = "REGRESSED"
			regressed++
		} else if afterP > beforeP+maxDrop || afterR > beforeR+maxDrop {
			verdict = "improved"
		}
		fmt.Fprintf(stdout, "%-42s %-16s %-16s %-6d %s\n", name, change(beforeP, afterP), change(beforeR, afterR), check.stale, verdict)
	}
	fmt.Fprintf(stdout, "regressed: %d\n", regressed)
	return regressed
}

func dropped(before float64, after float64, samples int, maxDrop float64) bool {
	return samples >= minScored && before >= 0 && before-max(after, 0) > maxDrop
}

func change(before float64, after float64) string {
	return ratio(before) + " -> " + ratio(after)
}

func ratio(value float64) string {
	if value < 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.0f%%", value*100)
}

func readGold(run string) ([]GoldRow, error) {
	return readJSONLines[GoldRow](filepath.Join(run, goldFile))
}

func withinVocabulary(definition Definition, allowed []string, items []string) []string {
	if definition.Vocabulary != vocabularyObserved || len(allowed) == 0 {
		return items
	}
	known := canonicalItems(allowed)
	mapped := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.Contains(known, item) {
			item = vocabularyRest
		}
		if !slices.Contains(mapped, item) {
			mapped = append(mapped, item)
		}
	}
	return mapped
}
