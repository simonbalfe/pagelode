package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os/signal"
	"syscall"
	"time"

	"github.com/simonbalfe/pagelode/internal/api"
	"github.com/simonbalfe/pagelode/internal/store"
	"github.com/simonbalfe/pagelode/pkg/browser"
	"github.com/simonbalfe/pagelode/pkg/discovery"
	"github.com/simonbalfe/pagelode/pkg/emails"
	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/google"
	"github.com/simonbalfe/pagelode/pkg/site"
	"github.com/simonbalfe/pagelode/pkg/sitemap"
	"github.com/simonbalfe/pagelode/pkg/tech"
)

const version = "0.1.0"

type application struct {
	emailFinder    *emails.Service
	mapper         *sitemap.Service
	extractor      *fetch.Service
	discoverer     *discovery.Service
	extractLimiter *fetch.Limiter
	google         *google.Service
	routes         *fetch.Routes
	store          *store.Store
}

func Run(args []string, stdout io.Writer, stderr io.Writer) error {
	if len(args) == 0 {
		writeRootHelp(stdout)
		return nil
	}
	if handled, err := handleHelp(args, stdout); handled {
		return err
	}
	if args[0] == "version" || args[0] == "--version" || args[0] == "-v" {
		fmt.Fprintf(stdout, "PageLode %s\n", version)
		return nil
	}

	log.SetOutput(io.Discard)
	configuration, err := LoadConfig()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if configuration.PprofAddr != "" {
		go startPprof(configuration.PprofAddr)
	}
	if args[0] == "emails" {
		return emailsCommand(configuration, args[1:], stdout, stderr)
	}
	if args[0] == "extract" && len(args) > 1 && args[1] == "batch" {
		return batchCommand(configuration, args[2:], stdout, stderr)
	}
	app, err := newApplication(context.Background(), configuration)
	if err != nil {
		return err
	}
	defer app.Close()

	if args[0] == "serve" {
		if len(args) != 1 {
			return errors.New("serve does not accept arguments")
		}
		return app.serve(configuration, stdout)
	}
	if args[0] == "profile" {
		return profileCommand(configuration, args[1:], stdout, stderr)
	}
	if args[0] == "google" {
		return app.googleSearch(configuration, args[1:], stdout, stderr)
	}
	if args[0] == "check" {
		return app.check(configuration, args[1:], stdout, stderr)
	}
	if args[0] == "map" {
		if len(args) > 1 && args[1] == "endpoints" {
			return app.endpoints(configuration, args[2:], stdout, stderr)
		}
		return app.siteMap(configuration, args[1:], stdout, stderr)
	}
	if args[0] == "extract" {
		args = args[1:]
	}
	return app.extract(configuration, args, stdout, stderr)
}

func newApplication(ctx context.Context, configuration Config) (*application, error) {
	if configuration.DatabaseURL == "" {
		return wire(configuration, nil)
	}
	persistence, err := store.Open(ctx, configuration.DatabaseURL)
	if err != nil {
		return nil, err
	}
	app, err := wire(configuration, persistence)
	if err != nil {
		persistence.Close()
		return nil, err
	}
	return app, nil
}

func wire(configuration Config, persistence *store.Store) (*application, error) {
	routes := fetch.NewRoutes(configuration.RouteTTL, configuration.ProtectedDomains)
	clearances := fetch.NewClearances(configuration.RouteTTL)
	googleCookies := google.NewPool(configuration.GoogleCookieUses, configuration.ProxyURL != "")
	var generations browser.GenerationStore
	if persistence != nil {
		if err := routes.Restore(persistence); err != nil {
			return nil, err
		}
		if err := clearances.Restore(persistence); err != nil {
			return nil, err
		}
		if err := googleCookies.Restore(persistence); err != nil {
			return nil, err
		}
		generations = persistence
	}
	identities, err := browser.NewIdentities(configuration.ProxyURL, configuration.BrowserIdentities, generations)
	if err != nil {
		return nil, err
	}
	browserClient, err := browser.New(configuration.BrowserURLs, configuration.BrowserToken, configuration.BrowserSettle, configuration.BrowserNodeSlots, configuration.LightpandaNodeSlots, identities)
	if err != nil {
		return nil, fmt.Errorf("configure browser service: %w", err)
	}
	browserClient.WithBlockAssets(configuration.BrowserBlockAssets)
	extractLimiter := fetch.NewLimiter(configuration.MaxConcurrency, configuration.MaxWaiting)
	httpClient := fetch.NewFollowingHTTPClient(identities.ProxyFor).WithTimeout(configuration.HTTPTimeout)
	capSolverFetcher, captchaTasks, err := capSolver(configuration)
	if err != nil {
		return nil, err
	}
	renderer := browser.NewSolver(browserClient, captchaTasks, httpClient)
	emailLoader := emails.NewLoader(httpClient, renderer, capSolverFetcher, routes)
	var lightpanda fetch.Fetcher
	if configuration.LightpandaTimeout > 0 {
		lightpanda = browserClient.Lightpanda(configuration.LightpandaTimeout)
	}
	return &application{
		mapper:         sitemap.New(httpClient, extractLimiter).WithBrowser(browserClient),
		emailFinder:    emails.New(emailLoader, extractLimiter, configuration.MaxConcurrency),
		discoverer:     discovery.New(renderer).WithProxy(configuration.ProxyURL != "").WithScripts(httpClient),
		google:         google.New(googleCookies, browser.NewOneOff(browserClient, captchaTasks, httpClient), httpClient, extractLimiter),
		extractor:      extractor(configuration, httpClient, fetch.NewPlainClient(identities.ProxyFor), lightpanda, renderer, capSolverFetcher, routes, clearances).WithProxyFallback(identities),
		extractLimiter: extractLimiter,
		routes:         routes,
		store:          persistence,
	}, nil
}

func extractor(configuration Config, httpClient fetch.Fetcher, plainClient fetch.Fetcher, lightpanda fetch.Fetcher, renderer fetch.Fetcher, capSolverFetcher fetch.Fetcher, routes *fetch.Routes, clearances *fetch.Clearances) *fetch.Service {
	service := fetch.NewService(httpClient, plainClient, lightpanda, renderer, capSolverFetcher, routes, clearances)
	if configuration.DNSConcurrency == 0 {
		return service
	}
	return service.WithResolver(fetch.NewResolver(fetch.ResolverOptions{
		Server:      configuration.DNSServer,
		Concurrency: configuration.DNSConcurrency,
		Timeout:     configuration.DNSTimeout,
		CacheTTL:    configuration.DNSCacheTTL,
	}))
}

func capSolver(configuration Config) (fetch.Fetcher, browser.Tasks, error) {
	api := browser.NewCapSolverAPI(configuration.CapSolverAPIKey, configuration.CapSolverURL)
	if api == nil {
		return nil, nil, nil
	}
	proxyURL := configuration.CapSolverProxyURL
	if proxyURL != "" {
		resolveContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		resolved, err := browser.ResolveProxy(resolveContext, proxyURL)
		cancel()
		if err != nil {
			return nil, nil, fmt.Errorf("configure CapSolver: %w", err)
		}
		proxyURL = resolved
	}
	solverHTTP := fetch.NewHTTPClient(proxyURL).WithTimeout(configuration.HTTPTimeout)
	client, err := browser.NewCapSolver(api, proxyURL, solverHTTP, solverHTTP)
	if err != nil {
		return nil, nil, fmt.Errorf("configure CapSolver: %w", err)
	}
	if client == nil {
		return nil, api, nil
	}
	return client, api, nil
}

type extractFlags struct {
	json        *bool
	maxChars    *int
	mode        *string
	scroll      *int
	engine      *string
	waitFor     *string
	imageAlt    *bool
	keepChrome  *bool
	toggles     *bool
	blockAssets *bool
	tech        *bool
}

func defineExtractFlags(flags *flag.FlagSet) extractFlags {
	defined := extractFlags{
		json:        flags.Bool("json", false, "print the complete JSON result"),
		maxChars:    flags.Int("max-chars", fetch.DefaultMaxCharacters, "maximum Markdown characters to return (0 returns the whole page)"),
		mode:        flags.String("mode", string(fetch.ModeAuto), "content to keep: auto (whole cleaned page, article if cleaning lost it), article (main article only), or full (whole cleaned page)"),
		scroll:      flags.Int("scroll", 0, "scroll the page up to this many screens in the browser to load lazy content (0 disables, at most 50)"),
		engine:      flags.String("engine", string(fetch.EngineAuto), "loader to use: auto (HTTP first, browser when needed), http (never render), or browser (always render)"),
		waitFor:     flags.String("wait-for", "", "CSS selector the browser waits for (up to 10 s) before reading a rendered page"),
		imageAlt:    flags.Bool("image-alt", false, "keep image alt text inline as [img: alt] instead of Markdown images"),
		keepChrome:  flags.Bool("keep-chrome", false, "keep header, navigation, and footer text in trailing ## Header and ## Footer sections"),
		toggles:     flags.Bool("toggles", false, "render in the browser, click monthly/annual style switches, and return each state as a variant"),
		blockAssets: flags.Bool("block-assets", false, "skip images, fonts, media, and video embeds when the browser renders the page (PAGELODE_BROWSER_BLOCK_ASSETS=true does this for every render)"),
		tech:        flags.Bool("tech", false, "add a tech array of detected technologies (CDN, CMS, analytics, chat, consent, ecommerce, booking, video, anti-bot) to the JSON result (implies --json)"),
	}
	flags.BoolVar(defined.json, "j", false, "print the complete JSON result")
	return defined
}

func (a *application) extract(configuration Config, args []string, stdout io.Writer, stderr io.Writer) error {
	flags := newFlagSet("", stderr)
	defined := defineExtractFlags(flags)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeRootHelp(stdout)
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("provide one URL or domain")
	}

	ctx, cancel := context.WithTimeout(context.Background(), configuration.RequestTimeout)
	defer cancel()
	options := fetch.Options{MaxCharacters: *defined.maxChars, Mode: fetch.Mode(*defined.mode), Scroll: *defined.scroll, Engine: fetch.Engine(*defined.engine), WaitFor: *defined.waitFor, ImageAlt: *defined.imageAlt, KeepChrome: *defined.keepChrome, Toggles: *defined.toggles, BlockAssets: *defined.blockAssets}
	result, err := a.extractor.Extract(ctx, flags.Arg(0), options)
	if err != nil {
		return err
	}
	if *defined.json || *defined.tech {
		var output any = result
		if *defined.tech {
			output = struct {
				fetch.Result
				Tech []tech.Finding `json:"tech"`
			}{result, site.Technologies(result)}
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(output); err != nil {
			return fmt.Errorf("write result: %w", err)
		}
	} else if result.Content != "" {
		if _, err := fmt.Fprintln(stdout, result.Content); err != nil {
			return fmt.Errorf("write content: %w", err)
		}
		for _, variant := range result.Variants {
			if _, err := fmt.Fprintf(stdout, "\n## Variant: %s\n\n%s\n", variant.Label, variant.Content); err != nil {
				return fmt.Errorf("write content: %w", err)
			}
		}
	}
	if result.Outcome != "ok" {
		return fmt.Errorf("extraction %s%s", result.Outcome, attemptDetail(result.Attempts))
	}
	return nil
}

func (a *application) serve(configuration Config, output io.Writer) error {
	logger := slog.New(slog.NewJSONHandler(output, nil))
	apiServer := api.New(a.extractor, a.discoverer, a.extractLimiter, a.routes, configuration.RequestTimeout, logger).WithEmails(a.emailFinder).WithMap(a.mapper).WithGoogle(a.google)
	server := &http.Server{
		Addr:              configuration.Address,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      configuration.RequestTimeout + 5*time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown HTTP server", "error", err)
		}
	}()

	logger.Info("pagelode listening", "address", configuration.Address, "protected_domains", configuration.ProtectedDomains, "persisted_state", configuration.DatabaseURL != "")
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func (a *application) Close() {
	if a.store != nil {
		a.store.Close()
	}
}

func startPprof(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	_ = server.ListenAndServe()
}

func attemptDetail(attempts []fetch.Attempt) string {
	if len(attempts) == 0 || attempts[len(attempts)-1].Detail == "" {
		return ""
	}
	return ": " + attempts[len(attempts)-1].Detail
}
