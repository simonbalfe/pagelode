package main

import (
	"context"
	"errors"
	"flag"
	"strings"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/pipeline"
)

func crawlCommand(ctx context.Context, configuration config.Config, args []string) error {
	flags := flag.NewFlagSet("crawl", flag.ContinueOnError)
	input := flags.String("input", "", "CSV of company_id,website or one website per line")
	out := flags.String("out", "", "output directory")
	config.FormatFlag(flags, &configuration)
	selection := selectionFlags(flags, configuration)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *out == "" {
		return errors.New("crawl needs --input and --out")
	}
	return pipeline.CrawlSites(ctx, configuration, *input, *out, *selection, nil)
}

func selectionFlags(flags *flag.FlagSet, configuration config.Config) *pipeline.Selection {
	current := &pipeline.Selection{}
	flags.StringVar(&current.Recrawl, "recrawl", "", "re-crawl finished sites whose latest row matches: comma list of "+strings.Join(pipeline.RecrawlTerms, ", "))
	flags.BoolVar(&current.Shuffle, "shuffle", configuration.Shuffle, "randomise input order (PAGELODE_SHUFFLE)")
	flags.Uint64Var(&current.Seed, "seed", 0, "shuffle seed; 0 picks a random order")
	return current
}
