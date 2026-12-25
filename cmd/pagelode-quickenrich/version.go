package main

import (
	"fmt"
	"io"
)

const version = "0.1.0"

func versionCommand(stdout io.Writer) error {
	_, err := fmt.Fprintf(stdout, "pagelode-quickenrich %s\n", version)
	return err
}
