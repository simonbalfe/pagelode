package main

import (
	"fmt"
	"os"
)

const usage = `usage:
  go run ./scripts/google aio [-harvest query] [-replay query]
  go run ./scripts/google mint [-count 10] [-concurrency 2] [-database URL]
  go run ./scripts/google replay [-per-cookie 40] [-interval 3s] [-database URL]`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "aio":
		err = runOverview(os.Args[2:])
	case "mint":
		err = runMint(os.Args[2:])
	case "replay":
		err = runReplay(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "google %s failed: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}
