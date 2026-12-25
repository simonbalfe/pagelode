package config

import (
	"io"
	"log"
	"log/slog"
)

func ConfigureLogging(stderr io.Writer) {
	log.SetOutput(io.Discard)
	slog.SetDefault(slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))
}
