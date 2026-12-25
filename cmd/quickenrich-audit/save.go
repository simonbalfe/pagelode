package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/simonbalfe/pagelode/internal/archive"
	"github.com/simonbalfe/pagelode/internal/config"
)

func saveCommand(ctx context.Context, configuration config.Config, args []string) error {
	flags, run := runFlag("save")
	keep := flags.Bool("keep", false, "keep the local run directory after it is saved")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *run == "" {
		return errors.New("save needs --run")
	}
	if configuration.R2Endpoint == "" {
		return errors.New("save needs PAGELODE_R2_ENDPOINT, PAGELODE_R2_ACCESS_KEY_ID and PAGELODE_R2_SECRET_ACCESS_KEY")
	}
	return saveRun(ctx, configuration, *run, *keep)
}

func saveRun(ctx context.Context, configuration config.Config, run string, keep bool) error {
	connections, err := archive.Connect(ctx, configuration)
	if err != nil {
		return err
	}
	defer connections.Close()
	if connections.Objects == nil {
		slog.Warn("audit_not_saved", "run", run, "reason", "PAGELODE_R2_ENDPOINT is not set")
		return nil
	}
	return archive.SettleAudit(ctx, connections.Objects, connections.DB, run, keep)
}

func sweepAudits(ctx context.Context, configuration config.Config, directory string) {
	connections, err := archive.Connect(ctx, config.Config{R2Endpoint: configuration.R2Endpoint, R2AccessKeyID: configuration.R2AccessKeyID, R2SecretAccessKey: configuration.R2SecretAccessKey, R2Bucket: configuration.R2Bucket})
	if err != nil || connections.Objects == nil {
		return
	}
	if err := archive.SweepAudits(ctx, connections.Objects, directory); err != nil {
		slog.Warn("audit_sweep_failed", "error", err.Error())
	}
}

func restoreCommand(ctx context.Context, configuration config.Config, args []string) error {
	flags, run := runFlag("restore")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *run == "" {
		return errors.New("restore needs --run")
	}
	connections, err := archive.Connect(ctx, config.Config{R2Endpoint: configuration.R2Endpoint, R2AccessKeyID: configuration.R2AccessKeyID, R2SecretAccessKey: configuration.R2SecretAccessKey, R2Bucket: configuration.R2Bucket})
	if err != nil {
		return err
	}
	if connections.Objects == nil {
		return errors.New("restore needs PAGELODE_R2_ENDPOINT, PAGELODE_R2_ACCESS_KEY_ID and PAGELODE_R2_SECRET_ACCESS_KEY")
	}
	return archive.RestoreAudit(ctx, connections.Objects, *run)
}
