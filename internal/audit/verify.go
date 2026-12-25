package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

var ErrVerifyFailed = errors.New("audit: verification failed")

type VerifyOptions struct {
	Crawl      string
	Sample     int
	Only       string
	GoldenOnly bool
	AllRules   bool
	Examples   int
	Strict     bool
}

const stabilityEvery = 10

func Verify(ctx context.Context, options VerifyOptions, stdout io.Writer) error {
	screen := newScreen(stdout)
	steps := 3
	if options.GoldenOnly {
		steps = 1
	}
	title := "Signal verification"
	details := []string{fmt.Sprintf("detector %s · %d signals · %d cores", detect.Version, len(detect.Attributes), runtime.NumCPU())}
	if !options.GoldenOnly {
		details = append(details, "crawl "+options.Crawl)
	}
	screen.banner(title, details...)

	screen.step(1, steps, "Golden cases: known tricky inputs with a fixed expected answer")
	goldenFailed, err := runGoldenSuite(ctx, screen)
	if err != nil {
		return err
	}
	failed := goldenFailed
	if !options.GoldenOnly {
		scan, err := scanCrawl(ctx, options, screen)
		if err != nil {
			return err
		}
		scan.render(screen, options, 2, steps)
		failed += scan.hardFailures()
	}
	screen.blank()
	if failed > 0 {
		screen.line("%s %d hard failures", screen.red("✘ VERDICT FAIL"), failed)
		if options.Strict {
			return fmt.Errorf("%w: %d", ErrVerifyFailed, failed)
		}
		return nil
	}
	screen.line("%s every hard check passed", screen.green("✔ VERDICT PASS"))
	return nil
}

func runGoldenSuite(ctx context.Context, screen *screen) (int, error) {
	cases, err := loadGolden()
	if err != nil {
		return 0, err
	}
	failed := 0
	started := time.Now()
	for _, item := range cases {
		outcome := runGoldenCase(ctx, item)
		if outcome.passed {
			screen.line("  %s %s  %s", screen.green("✔"), screen.dim(pad(item.Attribute, 26)), item.Why)
			continue
		}
		failed++
		screen.line("  %s %s  %s", screen.red("✘"), pad(item.Attribute, 26), screen.bold(item.Why))
		screen.line("      %s %s", screen.dim("expected"), item.Expect.describe())
		screen.line("      %s %s", screen.dim("actual  "), screen.red(shorten(outcome.actual, 100)))
	}
	line := fmt.Sprintf("%d of %d golden cases pass in %s", len(cases)-failed, len(cases), time.Since(started).Round(time.Millisecond))
	if failed > 0 {
		screen.line("\n  %s", screen.red(line))
	} else {
		screen.line("\n  %s", screen.green(line))
	}
	return failed, nil
}

type verifyJob struct {
	snapshot model.Snapshot
	recheck  bool
}

type group struct {
	check     string
	attribute string
	rule      string
	hard      bool
	count     int
	examples  []example
}

type example struct {
	site   string
	detail string
}

type signalStats struct {
	kind      detect.Kind
	valued    int
	nulls     int
	hard      int
	soft      int
	byCheck   map[string]int
	ruleNames map[string]bool
}

type ruleStats struct {
	attribute  string
	fires      int
	sites      int
	verified   int
	unverified int
	skipped    int
}

type crawlScan struct {
	started    time.Time
	finished   time.Duration
	read       int
	skipped    int
	detected   int
	statuses   map[model.Status]int
	signals    map[string]*signalStats
	rules      map[string]*ruleStats
	groups     map[string]*group
	stable     int
	unstable   int
	perSecond  float64
	maxExample int
}

func newCrawlScan(examples int) *crawlScan {
	scan := &crawlScan{started: time.Now(), statuses: map[model.Status]int{}, signals: map[string]*signalStats{}, rules: map[string]*ruleStats{}, groups: map[string]*group{}, maxExample: examples}
	for _, attribute := range detect.Attributes {
		scan.signals[attribute.Name] = &signalStats{kind: attribute.Kind, byCheck: map[string]int{}, ruleNames: map[string]bool{}}
	}
	return scan
}

func (s *crawlScan) add(snapshot model.Snapshot, report siteReport) {
	site := snapshot.Site.Website
	s.detected++
	for name, stats := range s.signals {
		if report.populated[name] {
			stats.valued++
		}
		if report.nulls[name] {
			stats.nulls++
		}
	}
	seenRules := map[string]bool{}
	for _, observation := range report.observations {
		key := observation.rule
		stats := s.rules[key]
		if stats == nil {
			stats = &ruleStats{attribute: observation.attribute}
			s.rules[key] = stats
		}
		stats.fires++
		if !seenRules[key] {
			stats.sites++
			seenRules[key] = true
		}
		switch {
		case observation.skipped:
			stats.skipped++
		case observation.verified:
			stats.verified++
		default:
			stats.unverified++
		}
		s.signals[observation.attribute].ruleNames[key] = true
	}
	for _, item := range report.violations {
		s.record(site, item)
	}
}

func (s *crawlScan) record(site string, item violation) {
	key := item.check + "|" + item.attribute + "|" + item.rule
	entry := s.groups[key]
	if entry == nil {
		entry = &group{check: item.check, attribute: item.attribute, rule: item.rule, hard: item.hard}
		s.groups[key] = entry
	}
	entry.count++
	if len(entry.examples) < s.maxExample {
		entry.examples = append(entry.examples, example{site: site, detail: item.detail})
	}
	stats := s.signals[item.attribute]
	stats.byCheck[item.check]++
	if item.hard {
		stats.hard++
	} else {
		stats.soft++
	}
}

func (s *crawlScan) hardFailures() int {
	total := 0
	for _, entry := range s.groups {
		if entry.hard {
			total += entry.count
		}
	}
	return total
}

func scanCrawl(ctx context.Context, options VerifyOptions, screen *screen) (*crawlScan, error) {
	total := countSites(options.Crawl)
	stride := 1
	if options.Sample > 0 && total > options.Sample {
		stride = (total + options.Sample - 1) / options.Sample
	}
	expected := total
	if stride > 1 {
		expected = (total + stride - 1) / stride
	}
	screen.step(2, 3, fmt.Sprintf("Crawl scan: detect every site, then check every value and every rule (%s sites)", thousands(total)))
	reader, err := store.Open(options.Crawl)
	if err != nil {
		return nil, fmt.Errorf("audit: open crawl: %w", err)
	}
	defer reader.Close()
	scan := newCrawlScan(max(options.Examples, 1))
	workers := max(runtime.NumCPU()-1, 1)
	jobs := make(chan verifyJob, workers*2)
	var group sync.WaitGroup
	var lock sync.Mutex
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for job := range jobs {
				report, steady := verifySnapshot(ctx, job.snapshot, job.recheck)
				lock.Lock()
				scan.add(job.snapshot, report)
				scan.recordStability(job.recheck, steady)
				lock.Unlock()
			}
		}()
	}
	feedErr := feedSnapshots(ctx, reader, stride, jobs, scan, &lock, func() {
		lock.Lock()
		defer lock.Unlock()
		screen.progress(scan.progressLine(screen, expected))
	})
	close(jobs)
	group.Wait()
	screen.endProgress()
	scan.finished = time.Since(scan.started)
	scan.perSecond = float64(scan.detected) / max(scan.finished.Seconds(), 0.001)
	if feedErr != nil {
		return nil, feedErr
	}
	screen.line("  %s read %s sites, detected %s, skipped %s that were not crawled, in %s (%.0f sites/s)",
		screen.green("✔"), thousands(scan.read), thousands(scan.detected), thousands(scan.skipped), scan.finished.Round(time.Second), scan.perSecond)
	return scan, nil
}

func feedSnapshots(ctx context.Context, reader *store.Reader, stride int, jobs chan<- verifyJob, scan *crawlScan, lock *sync.Mutex, tick func()) error {
	last := time.Now()
	index := 0
	for ctx.Err() == nil {
		snapshot, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("audit: read crawl: %w", err)
		}
		index++
		lock.Lock()
		scan.statuses[snapshot.Site.CrawlStatus]++
		lock.Unlock()
		if (index-1)%stride != 0 {
			continue
		}
		if !snapshot.Site.Detectable() {
			lock.Lock()
			scan.read++
			scan.skipped++
			lock.Unlock()
			continue
		}
		lock.Lock()
		scan.read++
		recheck := scan.read%stabilityEvery == 0
		lock.Unlock()
		jobs <- verifyJob{snapshot: snapshot, recheck: recheck}
		if time.Since(last) > 120*time.Millisecond {
			tick()
			last = time.Now()
		}
	}
	return ctx.Err()
}

func verifySnapshot(ctx context.Context, snapshot model.Snapshot, checkStability bool) (siteReport, bool) {
	result, _ := detect.Run(ctx, snapshot, nil, time.Now().UTC())
	report := checkSite(snapshot, result)
	steady := true
	if checkStability {
		again, _ := detect.Run(ctx, snapshot, nil, time.Now().UTC())
		steady = signature(result) == signature(again)
	}
	detect.Forget(snapshot.Site.CrawlID)
	if !steady {
		report.violations = append(report.violations, violation{check: checkStable, attribute: firstDifference(result, snapshot), detail: "two detector runs on the same crawl gave different values", hard: true})
	}
	return report, steady
}

func (s *crawlScan) recordStability(rechecked bool, steady bool) {
	if !rechecked {
		return
	}
	if steady {
		s.stable++
		return
	}
	s.unstable++
}

func signature(result detect.Result) string {
	row := map[string]any{}
	for key, value := range result.Row {
		if key != "detected_at" {
			row[key] = value
		}
	}
	encoded, _ := json.Marshal(row)
	lines := make([]string, 0, len(result.Evidence))
	for _, item := range result.Evidence {
		proofs := make([]string, 0, len(item.Evidence))
		for _, proof := range item.Evidence {
			text, _ := json.Marshal(proof)
			proofs = append(proofs, string(text))
		}
		slices.Sort(proofs)
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%s|%s", item.Attribute, item.Confidence, item.Method, item.NullReason, strings.Join(proofs, ";")))
	}
	slices.Sort(lines)
	return string(encoded) + "\n" + strings.Join(lines, "\n")
}

func firstDifference(result detect.Result, snapshot model.Snapshot) string {
	again, _ := detect.Run(context.Background(), snapshot, nil, time.Now().UTC())
	detect.Forget(snapshot.Site.CrawlID)
	for _, attribute := range detect.Attributes {
		first, _ := json.Marshal(result.Row[attribute.Name])
		second, _ := json.Marshal(again.Row[attribute.Name])
		if string(first) != string(second) {
			return attribute.Name
		}
	}
	return detect.Attributes[0].Name
}

func countSites(directory string) int {
	total := 0
	err := store.ScanTable(directory, store.SitesFile, func([]byte) error {
		total++
		return nil
	})
	if err != nil {
		return 0
	}
	return total
}

func (s *crawlScan) progressLine(screen *screen, expected int) string {
	elapsed := time.Since(s.started)
	rate := float64(s.read) / max(elapsed.Seconds(), 0.001)
	remaining := ""
	if expected > s.read && rate > 0 {
		remaining = "  eta " + (time.Duration(float64(expected-s.read)/rate) * time.Second).Round(time.Second).String()
	}
	return fmt.Sprintf("  %s %s/%s  %.0f sites/s%s", screen.bar(s.read, expected, 28), thousands(s.read), thousands(expected), rate, remaining)
}
