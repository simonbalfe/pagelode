package main

import (
	"context"
	"errors"

	"github.com/simonbalfe/pagelode/internal/quickenrich/api"
	"github.com/simonbalfe/pagelode/internal/config"
)

func serveCommand(ctx context.Context, configuration config.Config, args []string) error {
	if len(args) > 0 {
		return errors.New("serve takes no arguments; configure it with PAGELODE_API_* variables")
	}
	return api.Serve(ctx, configuration, version)
}
