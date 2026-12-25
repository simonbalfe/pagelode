package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/llm"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

type RunOptions struct {
	Crawl       string
	Detect      string
	Out         string
	Seed        int64
	Random      int
	Flagged     int
	State       int
	DeepPages   int
	PickModel   string
	Only        []string
	Concurrency int
	MaxCost     float64
	Models      []string
	LLM         llm.Config
	AdLibrary   *fetch.AdLibrary
}

type job struct {
	site     PlanSite
	snapshot model.Snapshot
}

func Run(ctx context.Context, options RunOptions) error {
	definitions, err := LoadDefinitions()
	if err != nil {
		return err
	}
	if definitions, err = definitions.only(options.Only); err != nil {
		return err
	}
	plan, err := preparePlan(options, definitions)
	if err != nil {
		return err
	}
	book, err := openLedger(options.Out, options.MaxCost)
	if err != nil {
		return err
	}
	defer book.file.Close()
	err = judgeSites(ctx, options, definitions, plan, book)
	slog.Info("audit_judged", "spent_usd", book.total(), "failed_calls", book.failed)
	if err != nil && !errors.Is(err, errBudget) {
		return err
	}
	if scoreErr := Score(options.Out); scoreErr != nil {
		return scoreErr
	}
	return err
}

func preparePlan(options RunOptions, definitions Definitions) (Plan, error) {
	if plan, err := readPlan(options.Out); err == nil {
		return plan, nil
	}
	source, err := loadSampleSource(options.Crawl, options.Detect)
	if err != nil {
		return Plan{}, err
	}
	plan, err := buildPlan(options, definitions, source)
	if err != nil {
		return Plan{}, err
	}
	if err := os.MkdirAll(options.Out, 0o755); err != nil {
		return Plan{}, fmt.Errorf("audit: run directory: %w", err)
	}
	if err := buildCorpus(options.Out, options.Crawl, options.Detect, plan); err != nil {
		return Plan{}, err
	}
	slog.Info("audit_planned", "sites", len(plan.Sites), "detector_version", plan.DetectorVersion)
	return plan, writeJSON(filepath.Join(options.Out, planFile), plan)
}

func judgeSites(ctx context.Context, options RunOptions, definitions Definitions, plan Plan, book *ledger) error {
	reader, err := store.Open(filepath.Join(options.Out, corpusCrawl))
	if err != nil {
		return err
	}
	defer reader.Close()
	sites := map[string]PlanSite{}
	for _, site := range plan.Sites {
		sites[site.CrawlID] = site
	}
	clients := make(map[string]*llm.Client, len(plan.Models))
	for _, name := range plan.Models {
		config := options.LLM
		config.Model = name
		clients[name] = llm.New(config)
	}
	named := definitions.byName()
	var picker *llm.Client
	if plan.PickModel != "" {
		config := options.LLM
		config.Model = plan.PickModel
		picker = llm.New(config)
	}
	fetcher := newFreshFetcher(definitions.DeepLinkHints, plan.DeepPages, picker, options.AdLibrary)
	fetcher.onSpend = book.spend
	jobs := make(chan job)
	work, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var workers sync.WaitGroup
	for range max(options.Concurrency, 1) {
		workers.Go(func() {
			for current := range jobs {
				if work.Err() != nil {
					continue
				}
				if err := judgeSite(work, options.Out, plan, named, clients, fetcher, book, current); err != nil {
					cancel(err)
				}
			}
		})
	}
	finished := 0
	var readErr error
	for work.Err() == nil {
		snapshot, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			readErr = err
			break
		}
		if site, ok := sites[snapshot.Site.CrawlID]; ok {
			jobs <- job{site: site, snapshot: snapshot}
			finished++
			if finished%25 == 0 {
				slog.Info("audit_progress", "sites", finished, "of", len(plan.Sites), "spent_usd", book.total())
			}
		}
	}
	close(jobs)
	workers.Wait()
	if cause := context.Cause(work); cause != nil && !errors.Is(cause, context.Canceled) {
		return cause
	}
	return errors.Join(readErr, ctx.Err())
}

func pageQuestions(site PlanSite, named map[string]Definition) []string {
	var questions []string
	for _, attribute := range site.Attributes {
		definition := named[attribute]
		if definition.Route == RoutePage {
			questions = append(questions, definition.Question)
		}
	}
	return questions
}

func judgeSite(ctx context.Context, run string, plan Plan, named map[string]Definition, clients map[string]*llm.Client, fetcher *freshFetcher, book *ledger, current job) error {
	byRoute := map[string][]Definition{}
	for _, attribute := range current.site.Attributes {
		definition := named[attribute]
		byRoute[definition.Route] = append(byRoute[definition.Route], definition)
	}
	fresh, err := fetcher.load(ctx, run, current.site, current.snapshot, pageQuestions(current.site, named), len(byRoute[RouteDNS]) > 0)
	if err != nil {
		return err
	}
	var calls []judgeCall
	for _, route := range routes {
		attributes := byRoute[route]
		if len(attributes) == 0 || (route == RouteDNS && fresh.DNS == nil) {
			continue
		}
		bundle := buildBundle(route, current.snapshot, fresh)
		for _, name := range plan.Models {
			calls = append(calls, judgeCall{site: current.site, route: route, attributes: attributes, bundle: bundle, vocabulary: plan.Vocabulary, clientModel: name, client: clients[name], promptDir: filepath.Join(run, promptsDir)})
		}
	}
	return runJudges(ctx, calls, book)
}

func runJudges(ctx context.Context, calls []judgeCall, book *ledger) error {
	failures := make([]error, len(calls))
	var group sync.WaitGroup
	for index, call := range calls {
		group.Go(func() {
			failures[index] = runJudge(ctx, call, book)
		})
	}
	group.Wait()
	return errors.Join(failures...)
}
