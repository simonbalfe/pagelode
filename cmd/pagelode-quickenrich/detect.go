package main

import (
	"context"
	"errors"
	"flag"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/pipeline"
)

func detectCommand(ctx context.Context, configuration config.Config, args []string) error {
	flags := flag.NewFlagSet("detect", flag.ContinueOnError)
	in := flags.String("in", "", "crawl output directory")
	out := flags.String("out", "", "detection output directory")
	config.FormatFlag(flags, &configuration)
	useLLM := flags.Bool("llm", false, "run the LLM classification pass")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *in == "" || *out == "" {
		return errors.New("detect needs --in and --out")
	}
	return pipeline.DetectSites(ctx, configuration, *in, *out, *useLLM)
}
