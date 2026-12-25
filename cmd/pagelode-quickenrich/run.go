package main

import (
	"context"
	"errors"
	"flag"
	"path/filepath"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/pipeline"
)

func runCommand(ctx context.Context, configuration config.Config, args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	input := flags.String("input", "", "CSV of company_id,website or one website per line")
	out := flags.String("out", "", "output directory")
	config.FormatFlag(flags, &configuration)
	useLLM := flags.Bool("llm", false, "run the LLM classification pass")
	selection := selectionFlags(flags, configuration)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *out == "" {
		return errors.New("run needs --input and --out")
	}
	crawled := filepath.Join(*out, "crawl")
	if err := pipeline.CrawlSites(ctx, configuration, *input, crawled, *selection, nil); err != nil {
		return err
	}
	return pipeline.DetectSites(ctx, configuration, crawled, filepath.Join(*out, "detect"), *useLLM)
}
