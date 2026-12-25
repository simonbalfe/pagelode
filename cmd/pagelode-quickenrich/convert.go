package main

import (
	"errors"
	"flag"

	"github.com/simonbalfe/pagelode/internal/pipeline"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

func convertCommand(args []string) error {
	flags := flag.NewFlagSet("convert", flag.ContinueOnError)
	in := flags.String("in", "", "crawl or detect output directory")
	out := flags.String("out", "", "empty output directory")
	format := flags.String("format", string(store.Parquet), "output format: jsonl or parquet")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *in == "" || *out == "" {
		return errors.New("convert needs --in and --out")
	}
	parsed, err := store.ParseFormat(*format)
	if err != nil {
		return err
	}
	return store.Convert(*in, *out, parsed, pipeline.AttributeColumns())
}
