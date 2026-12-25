package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/simonbalfe/pagelode/internal/config"
)

const usage = `quickenrich-audit scores a detection run with blind AI judges and free rule checks.

Usage:
  quickenrich-audit run    --crawl DIR --detect DIR --out DIR [--models A,B] [--only SIGNALS] [--random N] [--flagged N] [--state N]
                           [--seed N] [--deep-pages N] [--pick-model MODEL] [--concurrency N] [--max-cost USD] [--keep]
                                                             blind AI judges score a detection run against the crawled sites
  quickenrich-audit verify --crawl DIR [--sample N] [--only SIGNAL] [--rules] [--examples N] [--strict] | verify --golden-only
                                                             free checks on every value and rule, no AI calls
  quickenrich-audit score  --run DIR | check --run DIR --detect DIR [--max-drop F] [--strict] | save --run DIR [--keep] | restore --run DIR

A finished run saves itself: uploaded to R2, loaded into Postgres (now with DATABASE_URL, else by the VPS), then its local directory is removed unless --keep; restore pulls a removed run back from R2.
Settings come from PAGELODE_* environment variables; run needs OPENROUTER_API_KEY unless every model is claude-code/<model> or pi/<provider>/<model>.
`

func main() {
	if err := execute(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "quickenrich-audit:", err)
		os.Exit(1)
	}
}

func execute(args []string, stdout io.Writer, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	config.ConfigureLogging(stderr)
	configuration, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return dispatch(ctx, configuration, args[0], args[1:], stdout)
}

func dispatch(ctx context.Context, configuration config.Config, command string, args []string, stdout io.Writer) error {
	switch command {
	case "run":
		return runCommand(ctx, configuration, args)
	case "verify":
		return verifyCommand(ctx, args, stdout)
	case "score":
		return scoreCommand(args)
	case "check":
		return checkCommand(args, stdout)
	case "save":
		return saveCommand(ctx, configuration, args)
	case "restore":
		return restoreCommand(ctx, configuration, args)
	}
	return fmt.Errorf("unknown command %q", command)
}

func runFlag(name string) (*flag.FlagSet, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	run := flags.String("run", "", "audit run directory")
	return flags, run
}
