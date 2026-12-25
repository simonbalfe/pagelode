package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/simonbalfe/pagelode/internal/config"
)

const usage = `pagelode-quickenrich crawls company websites and detects the QuickEnrich attributes.

Usage:
  pagelode-quickenrich crawl  --input sites.csv --out DIR [--format parquet|jsonl] [--recrawl LIST] [--shuffle] [--seed N]
                                                             phases 1-2: triage, link discovery, page crawl
  pagelode-quickenrich detect --in DIR --out DIR [--format parquet|jsonl] [--llm]
                                                             phase 3: attributes from saved pages (re-runnable)
  pagelode-quickenrich convert --in DIR --out DIR [--format parquet|jsonl]
                                                             lossless JSONL <-> Parquet copy of crawl or detect output
  pagelode-quickenrich run    --input sites.csv --out DIR [--format parquet|jsonl] [--llm] [--recrawl LIST] [--shuffle] [--seed N]
  pagelode-quickenrich site   [--llm] <domain>               crawl and detect one site, print the attribute row
  pagelode-quickenrich serve                                 HTTP API: POST /v1/sites, POST /v1/batches, GET /v1/batches[/ID[/results]]
  pagelode-quickenrich batch  submit --input sites.csv [--llm] | list | status ID | results [--table T] ID
                                                             send work to the API at PAGELODE_API_URL
  pagelode-quickenrich shards split --input CSV|r2:KEY --run PREFIX [--size N] [--seed N]
  pagelode-quickenrich shards run --run PREFIX [--work DIR] [--shard N] [--hold]
  pagelode-quickenrich shards summary --run PREFIX [--boxes N]
                                                             crawl-only shard runs through R2 PAGELODE_R2_BUCKET
  pagelode-quickenrich version

Input is a CSV with company_id,website columns, or one website per line.
--recrawl re-runs finished sites whose latest row matches any of: blocked, dead,
error, redirected_unrelated, parked, render_skipped, thin (live, no pages beyond home).
Settings come from PAGELODE_* environment variables. With PAGELODE_API_URL set,
site runs on the API instead of locally.
The accuracy audit is a separate binary: quickenrich-audit.
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "pagelode:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	if args[0] == "version" {
		return versionCommand(stdout)
	}
	config.ConfigureLogging(stderr)
	configuration, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if configuration.PprofAddr != "" && args[0] != "serve" {
		go startPprof(configuration.PprofAddr)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return dispatch(ctx, configuration, args[0], args[1:], stdout)
}

func startPprof(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	_ = server.ListenAndServe()
}

func dispatch(ctx context.Context, configuration config.Config, command string, args []string, stdout io.Writer) error {
	switch command {
	case "crawl":
		return crawlCommand(ctx, configuration, args)
	case "detect":
		return detectCommand(ctx, configuration, args)
	case "convert":
		return convertCommand(args)
	case "run":
		return runCommand(ctx, configuration, args)
	case "site":
		return siteCommand(ctx, configuration, args, stdout)
	case "serve":
		return serveCommand(ctx, configuration, args)
	case "batch":
		return batchCommand(ctx, configuration, args, stdout)
	case "shards":
		return shardsCommand(ctx, configuration, args, stdout)
	}
	return fmt.Errorf("unknown command %q", command)
}
