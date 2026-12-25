package main

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/simonbalfe/pagelode/internal/audit"
)

func verifyCommand(ctx context.Context, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	options := audit.VerifyOptions{}
	flags.StringVar(&options.Crawl, "crawl", "", "crawl directory with sites, pages, links and html")
	flags.IntVar(&options.Sample, "sample", 0, "check about this many sites, spread evenly (0 checks all)")
	flags.StringVar(&options.Only, "only", "", "show one signal only")
	flags.BoolVar(&options.GoldenOnly, "golden-only", false, "run only the golden cases, no crawl needed")
	flags.BoolVar(&options.AllRules, "rules", false, "list every rule, not only the ones that fail")
	flags.IntVar(&options.Examples, "examples", 3, "example sites to show for each failing check")
	flags.BoolVar(&options.Strict, "strict", false, "exit non-zero when a hard check fails")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if options.Crawl == "" && !options.GoldenOnly {
		return errors.New("verify needs --crawl or --golden-only")
	}
	return audit.Verify(ctx, options, stdout)
}
