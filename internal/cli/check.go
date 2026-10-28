package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/site"
)

type checkFlags struct {
	json        *bool
	tech        *bool
	english     *bool
	noRender    *bool
	blockAssets *bool
}

func defineCheckFlags(flags *flag.FlagSet) checkFlags {
	defined := checkFlags{
		json:        flags.Bool("json", false, "print the complete JSON report"),
		tech:        flags.Bool("tech", false, "detect the technologies the home page uses (CMS, CDN, chat, consent, ecommerce, booking, video, anti-bot)"),
		english:     flags.Bool("english", false, "when the site is not in English, look for its English version"),
		noRender:    flags.Bool("no-render", false, "never load the site in the browser service; JavaScript rendering stays unknown"),
		blockAssets: flags.Bool("block-assets", false, "skip images, fonts, media, and video embeds when the browser renders the site (PAGELODE_BROWSER_BLOCK_ASSETS=true does this for every render)"),
	}
	flags.BoolVar(defined.json, "j", false, "print the complete JSON report")
	return defined
}

func (a *application) check(configuration Config, args []string, stdout, stderr io.Writer) error {
	flags := newFlagSet("check", stderr)
	defined := defineCheckFlags(flags)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("provide one URL or domain; place options before the URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), configuration.RequestTimeout)
	defer cancel()
	report, err := site.New(a.extractor).Check(ctx, flags.Arg(0), site.Options{Tech: *defined.tech, English: *defined.english, NoRender: *defined.noRender, BlockAssets: *defined.blockAssets})
	if err != nil {
		return err
	}
	if *defined.json {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return fmt.Errorf("write check: %w", err)
		}
		return nil
	}
	if _, err := io.WriteString(stdout, summary(report)); err != nil {
		return fmt.Errorf("write check: %w", err)
	}
	return nil
}

func summary(report site.Report) string {
	var builder strings.Builder
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&builder, "%-13s %s\n", label+":", value)
		}
	}
	status := string(report.Status)
	if report.Parked != nil && report.Parked.Vendor != "" {
		status += " (" + report.Parked.Vendor + ")"
	}
	if report.Placeholder != "" {
		status += " (" + report.Placeholder + ")"
	}
	line("status", status)
	if report.HTTPStatus != 0 {
		line("http", fmt.Sprint(report.HTTPStatus))
	}
	line("final url", report.FinalURL)
	if report.RedirectType != "" && report.RedirectType != site.RedirectNone {
		line("redirect", string(report.RedirectType))
	}
	if report.FinalURL != "" {
		line("cloudflare", yesNo(report.Cloudflare))
	}
	if report.Antibot != nil {
		line("antibot", report.Antibot.Vendor)
	}
	if report.JSRendering != nil {
		line("js rendering", yesNo(*report.JSRendering))
	}
	line("language", report.Language)
	line("english url", report.EnglishURL)
	line("nameservers", strings.Join(report.NameServers, ", "))
	line("addresses", strings.Join(report.Addresses, ", "))
	for _, finding := range report.Tech {
		line("tech", finding.Name+" ("+finding.Category+")")
	}
	for _, evidence := range report.Evidence {
		line("evidence", evidence.Signal+": "+evidence.Detail)
	}
	return builder.String()
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
