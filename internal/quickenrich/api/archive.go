package api

import (
	"context"
	"log/slog"
	"time"

	"github.com/simonbalfe/pagelode/internal/archive"
)

func runArchive(ctx context.Context, connections archive.Connections, directory string, interval time.Duration, finished <-chan struct{}) {
	defer connections.Close()
	for {
		if err := archive.SettleBatches(ctx, connections.Objects, connections.DB, directory); err != nil {
			slog.Error("archive_settle_failed", "error", err.Error())
		}
		if connections.DB != nil {
			if err := archive.LoadPending(ctx, connections.Objects, connections.DB); err != nil {
				slog.Error("archive_load_failed", "error", err.Error())
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-finished:
		case <-time.After(interval):
		}
	}
}
