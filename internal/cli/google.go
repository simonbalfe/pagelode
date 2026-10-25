package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/google"
)

type googleFlags struct {
	jsonOutput *bool
	aiOverview *bool
	fillPool   *int
	workers    *int
	stopAfter  *int
}

func defineGoogleFlags(flags *flag.FlagSet) googleFlags {
	return googleFlags{
		jsonOutput: flags.Bool("json", false, "print the complete JSON result"),
		aiOverview: flags.Bool("ai-overview", false, "also return Google's AI Overview as Markdown with its sources"),
		fillPool:   flags.Int("fill-pool", 0, "instead of searching, mint cookies in the browser until the pool holds this many usable ones (needs PAGELODE_DATABASE_URL)"),
		workers:    flags.Int("workers", 4, "browser searches at once with --fill-pool"),
		stopAfter:  flags.Int("stop-after-failures", 30, "with --fill-pool, stop after this many failed mints in a row (failures other than a rate-limited IP wait 5s)"),
	}
}

func (a *application) googleSearch(configuration Config, args []string, stdout, stderr io.Writer) error {
	flags := newFlagSet("google", stderr)
	options := defineGoogleFlags(flags)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	query := strings.Join(flags.Args(), " ")
	if *options.fillPool > 0 {
		if query != "" {
			return errors.New("--fill-pool takes no query")
		}
		if *options.workers < 1 || *options.stopAfter < 1 {
			return errors.New("--workers and --stop-after-failures must be at least 1")
		}
		return a.fillGooglePool(configuration, poolFill{target: *options.fillPool, workers: *options.workers, stopAfter: *options.stopAfter}, stderr)
	}
	if strings.TrimSpace(query) == "" {
		return errors.New("provide a search query; place options before the query")
	}
	ctx, cancel := context.WithTimeout(context.Background(), configuration.RequestTimeout)
	defer cancel()
	result, err := a.google.Search(ctx, google.Request{Query: query, AIOverview: *options.aiOverview})
	if err != nil {
		return err
	}
	if *options.jsonOutput {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(result); err != nil {
			return fmt.Errorf("write search: %w", err)
		}
	} else if _, err := io.WriteString(stdout, searchText(result)); err != nil {
		return fmt.Errorf("write search: %w", err)
	}
	if len(result.Results) == 0 && (result.AIOverview == nil || !result.AIOverview.Found) {
		return fmt.Errorf("google returned no results for %q", result.Query)
	}
	return nil
}

func searchText(result google.Search) string {
	var output strings.Builder
	if overview := result.AIOverview; overview != nil {
		if overview.Found {
			output.WriteString("AI Overview\n\n" + overview.Markdown + "\n")
			if len(overview.Sources) > 0 {
				output.WriteString("\nSources:\n")
				for _, source := range overview.Sources {
					fmt.Fprintf(&output, "- [%s](%s)\n", source.Title, source.URL)
				}
			}
		} else {
			output.WriteString("No AI Overview\n")
		}
		if len(result.Results) > 0 {
			output.WriteString("\nResults\n\n")
		}
	}
	for _, organic := range result.Results {
		fmt.Fprintf(&output, "%d. %s\n   %s\n", organic.Position, organic.Title, organic.URL)
		if organic.Snippet != "" {
			fmt.Fprintf(&output, "   %s\n", organic.Snippet)
		}
	}
	return output.String()
}
