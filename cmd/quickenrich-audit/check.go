package main

import (
	"errors"
	"io"

	"github.com/simonbalfe/pagelode/internal/audit"
)

func checkCommand(args []string, stdout io.Writer) error {
	flags, run := runFlag("check")
	detected := flags.String("detect", "", "detection output of the current rules on the run's corpus")
	maxDrop := flags.Float64("max-drop", 0.05, "largest allowed drop in precision or recall")
	strict := flags.Bool("strict", false, "fail when a signal regresses")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *run == "" || *detected == "" {
		return errors.New("check needs --run and --detect")
	}
	return audit.Check(audit.CheckOptions{Run: *run, Detect: *detected, MaxDrop: *maxDrop, Strict: *strict}, stdout)
}
