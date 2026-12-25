package main

import (
	"context"
	"errors"
	"flag"
	"path/filepath"
	"time"

	"github.com/simonbalfe/pagelode/internal/audit"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/llm"
)

const judgeCallTimeout = 180 * time.Second

func runCommand(ctx context.Context, configuration config.Config, args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	options := audit.RunOptions{}
	flags.StringVar(&options.Crawl, "crawl", "", "crawl output directory with its html directory")
	flags.StringVar(&options.Detect, "detect", "", "detection output directory")
	flags.StringVar(&options.Out, "out", "", "audit run directory; an existing one resumes")
	flags.Int64Var(&options.Seed, "seed", 1, "sampling seed")
	flags.IntVar(&options.Random, "random", 300, "random live sites judged on every signal")
	flags.IntVar(&options.Flagged, "flagged", 60, "flagged sites judged per signal")
	flags.IntVar(&options.State, "state", 100, "sites of any status judged on crawl state")
	flags.IntVar(&options.DeepPages, "deep-pages", 12, "uncrawled pages fetched per random site")
	flags.StringVar(&options.PickModel, "pick-model", "", "model that reads each random site's link and sitemap list and picks the pages to fetch (empty: keyword hints only; claude-code/<model> runs through the local claude CLI, pi/<provider>/<model> through the local pi CLI)")
	flags.IntVar(&options.Concurrency, "concurrency", 8, "sites judged at once")
	flags.Float64Var(&options.MaxCost, "max-cost", 25, "stop starting judge calls after this many USD")
	models := flags.String("models", configuration.AuditModels, "two comma-separated judge models (claude-code/<model> runs through the local claude CLI, pi/<provider>/<model> through the local pi CLI)")
	only := flags.String("only", "", "comma-separated signals to judge (empty: all)")
	keep := flags.Bool("keep", false, "keep the local run directory after it is saved")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *only != "" {
		options.Only = config.List(*only)
	}
	if options.Crawl == "" || options.Detect == "" || options.Out == "" {
		return errors.New("run needs --crawl, --detect and --out")
	}
	options.Models = config.List(*models)
	if len(options.Models) != 2 {
		return errors.New("run needs exactly two --models")
	}
	if configuration.LLMAPIKey == "" && usesOpenRouter(options) {
		return errors.New("run needs OPENROUTER_API_KEY")
	}
	options.LLM = llm.Config{BaseURL: configuration.LLMBaseURL, APIKey: configuration.LLMAPIKey, Timeout: judgeCallTimeout}
	options.AdLibrary = fetch.NewAdLibrary(fetch.AdLibraryOptions{ProxyURL: configuration.AdLibraryProxyURL, Concurrency: configuration.AdLibraryConcurrency, Timeout: configuration.AdLibraryTimeout})
	sweepAudits(ctx, configuration, filepath.Dir(options.Out))
	if err := audit.Run(ctx, options); err != nil {
		return err
	}
	return saveRun(ctx, configuration, options.Out, *keep)
}

func usesOpenRouter(options audit.RunOptions) bool {
	for _, model := range append([]string{options.PickModel}, options.Models...) {
		if model != "" && !llm.IsLocalCLI(model) {
			return true
		}
	}
	return false
}
