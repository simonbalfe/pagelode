package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/simonbalfe/pagelode/internal/quickenrich/api"
	"github.com/simonbalfe/pagelode/internal/apiclient"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/pipeline"
)

func batchCommand(ctx context.Context, configuration config.Config, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("batch needs a subcommand: submit, list, status or results")
	}
	remote, err := apiclient.New(configuration)
	if err != nil {
		return err
	}
	switch args[0] {
	case "submit":
		return submitBatch(ctx, remote, args[1:], stdout)
	case "list":
		return remote.Call(ctx, http.MethodGet, "/v1/batches", nil, stdout)
	case "status":
		id, err := batchArgument("status", args[1:])
		if err != nil {
			return err
		}
		return remote.Call(ctx, http.MethodGet, "/v1/batches/"+url.PathEscape(id), nil, stdout)
	case "results":
		return batchResults(ctx, remote, args[1:], stdout)
	}
	return fmt.Errorf("unknown batch subcommand %q", args[0])
}

func submitBatch(ctx context.Context, remote *apiclient.Client, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("batch submit", flag.ContinueOnError)
	input := flags.String("input", "", "CSV of company_id,website or one website per line")
	useLLM := flags.Bool("llm", false, "run the LLM classification pass")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" {
		return errors.New("batch submit needs --input")
	}
	inputs, err := pipeline.ReadInputs(*input)
	if err != nil {
		return err
	}
	request := api.BatchRequest{Sites: make([]api.SiteRequest, 0, len(inputs)), LLM: *useLLM}
	for _, current := range inputs {
		request.Sites = append(request.Sites, api.SiteRequest{CompanyID: current.CompanyID, Website: current.Website})
	}
	return remote.Call(ctx, http.MethodPost, "/v1/batches", request, stdout)
}

func batchResults(ctx context.Context, remote *apiclient.Client, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("batch results", flag.ContinueOnError)
	table := flags.String("table", "attributes", "attributes, evidence or sites")
	if err := flags.Parse(args); err != nil {
		return err
	}
	id, err := batchArgument("results", flags.Args())
	if err != nil {
		return err
	}
	return remote.Call(ctx, http.MethodGet, "/v1/batches/"+url.PathEscape(id)+"/results?table="+url.QueryEscape(*table), nil, stdout)
}

func batchArgument(command string, args []string) (string, error) {
	if len(args) != 1 {
		return "", fmt.Errorf("batch %s needs exactly one batch id", command)
	}
	return args[0], nil
}
