package main

import (
	"errors"
	"flag"
	"fmt"
)

func runOverview(args []string) error {
	flags := flag.NewFlagSet("aio", flag.ContinueOnError)
	harvestQuery := flags.String("harvest", "why is the sky blue", "query searched in the browser to mint the clearance")
	replayQuery := flags.String("replay", "how does a sourdough starter work", "query fetched over tls-client with the harvested cookies")
	if err := flags.Parse(args); err != nil {
		return err
	}
	browser := newService()
	identity := "aio-check-" + randomHex()
	defer browser.forget(identity)

	harvested, err := browser.harvest(identity, *harvestQuery)
	if err != nil {
		return err
	}
	browserPage, err := parse(harvested.StatusCode, harvested.HTML)
	if err != nil {
		return err
	}
	report("browser", *harvestQuery, browserPage)
	if browserPage.overview == "" {
		return errors.New("the browser page has no AI Overview")
	}

	replayed, err := replay(*replayQuery, harvested.Replay.Headers, harvested.Cookies)
	if err != nil {
		return err
	}
	report("replay", *replayQuery, replayed)
	if replayed.overview == "" {
		return errors.New("the replayed page has no AI Overview")
	}
	fmt.Println("google ai overview check passed")
	return nil
}

func report(source, query string, result page) {
	fmt.Printf("%s %q: status %d, title %q\n", source, query, result.status, result.title)
	if result.overview == "" {
		fmt.Println("  no AI Overview")
		return
	}
	excerpt := []rune(result.overview)
	if len(excerpt) > 400 {
		excerpt = append(excerpt[:400], '…')
	}
	fmt.Printf("  AI Overview (%d characters): %s\n", len([]rune(result.overview)), string(excerpt))
}
