package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"

	"github.com/simonbalfe/pagelode/internal/quickenrich/api"
	"github.com/simonbalfe/pagelode/internal/apiclient"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/pipeline"
)

func siteCommand(ctx context.Context, configuration config.Config, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("site", flag.ContinueOnError)
	useLLM := flags.Bool("llm", false, "run the LLM classification pass")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("site needs exactly one domain")
	}
	if configuration.APIURL != "" {
		return remoteSite(ctx, configuration, flags.Arg(0), *useLLM, stdout)
	}
	return localSite(ctx, configuration, flags.Arg(0), *useLLM, stdout)
}

func localSite(ctx context.Context, configuration config.Config, website string, useLLM bool, stdout io.Writer) error {
	report, err := pipeline.SiteReport(ctx, configuration, crawl.Input{CompanyID: website, Website: website}, useLLM)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func remoteSite(ctx context.Context, configuration config.Config, website string, useLLM bool, stdout io.Writer) error {
	remote, err := apiclient.New(configuration)
	if err != nil {
		return err
	}
	return remote.Call(ctx, http.MethodPost, "/v1/sites", api.SiteRequest{Website: website, LLM: useLLM}, stdout)
}
