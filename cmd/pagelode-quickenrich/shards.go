package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/simonbalfe/pagelode/internal/archive"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/shard"
)

func shardsCommand(ctx context.Context, configuration config.Config, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("shards needs a subcommand: split, run, detect or summary")
	}
	connections, err := archive.Connect(ctx, configuration)
	if err != nil {
		return err
	}
	defer connections.Close()
	if connections.Objects == nil {
		return errors.New("shards needs PAGELODE_R2_ENDPOINT, PAGELODE_R2_ACCESS_KEY_ID and PAGELODE_R2_SECRET_ACCESS_KEY")
	}
	switch args[0] {
	case "split":
		return splitShards(ctx, connections.Objects, args[1:], stdout)
	case "run":
		return runShards(ctx, configuration, connections.Objects, args[1:])
	case "detect":
		return detectShards(ctx, configuration, connections.Objects, args[1:])
	case "summary":
		return summarizeShards(ctx, connections.Objects, args[1:], stdout)
	}
	return fmt.Errorf("unknown shards subcommand %q", args[0])
}

func splitShards(ctx context.Context, objects archive.Objects, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("shards split", flag.ContinueOnError)
	input := flags.String("input", "", "CSV of company_id,website: a local path or r2:<key> in PAGELODE_R2_BUCKET")
	run := flags.String("run", "", "run prefix in the bucket, such as bench/1m-a")
	size := flags.Int("size", shard.DefaultSize, "sites per shard")
	seed := flags.Uint64("seed", 0, "shuffle seed; 0 picks a random order")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *run == "" {
		return errors.New("shards split needs --input and --run")
	}
	count, err := shard.Split(ctx, objects, *input, *run, *size, *seed)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d shards under %s/shards/\n", count, *run)
	return nil
}

func runShards(ctx context.Context, configuration config.Config, objects archive.Objects, args []string) error {
	flags := flag.NewFlagSet("shards run", flag.ContinueOnError)
	options := shard.RunOptions{}
	flags.StringVar(&options.Run, "run", "", "run prefix in the bucket, such as bench/1m-a")
	flags.StringVar(&options.Work, "work", "data/shards", "local directory for the shards in flight")
	flags.IntVar(&options.Shard, "shard", 0, "run only this shard number; 0 runs every shard without a done marker")
	flags.IntVar(&options.From, "from", 0, "first shard number to include (inclusive); 0 means no lower bound")
	flags.IntVar(&options.To, "to", 0, "last shard number to include (inclusive); 0 means no upper bound")
	flags.BoolVar(&options.Hold, "hold", false, "stay up after the last shard instead of exiting")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if options.Run == "" {
		return errors.New("shards run needs --run")
	}
	return shard.Run(ctx, configuration, objects, options)
}

func detectShards(ctx context.Context, configuration config.Config, objects archive.Objects, args []string) error {
	flags := flag.NewFlagSet("shards detect", flag.ContinueOnError)
	options := shard.DetectOptions{}
	flags.StringVar(&options.Run, "run", "", "run prefix in the bucket, such as runs/1m-20261216")
	flags.StringVar(&options.Work, "work", "data/shards", "local directory for shard detection in flight")
	flags.IntVar(&options.Shard, "shard", 0, "detect only this shard number; 0 detects every crawled shard without a detect done marker")
	flags.IntVar(&options.From, "from", 0, "first shard number to include (inclusive); 0 means no lower bound")
	flags.IntVar(&options.To, "to", 0, "last shard number to include (inclusive); 0 means no upper bound")
	flags.BoolVar(&options.LLM, "llm", false, "run the LLM classification pass")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if options.Run == "" {
		return errors.New("shards detect needs --run")
	}
	return shard.Detect(ctx, configuration, objects, options)
}

func summarizeShards(ctx context.Context, objects archive.Objects, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("shards summary", flag.ContinueOnError)
	run := flags.String("run", "", "run prefix in the bucket, such as bench/1m-a")
	boxes := flags.Int("boxes", 10, "boxes for the 30M projection")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *run == "" {
		return errors.New("shards summary needs --run")
	}
	summary, err := shard.Summarize(ctx, objects, *run)
	if err != nil {
		return err
	}
	return summary.Print(stdout, *boxes)
}
