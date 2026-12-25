package main

import (
	"errors"

	"github.com/simonbalfe/pagelode/internal/audit"
)

func scoreCommand(args []string) error {
	flags, run := runFlag("score")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *run == "" {
		return errors.New("score needs --run")
	}
	return audit.Score(*run)
}
