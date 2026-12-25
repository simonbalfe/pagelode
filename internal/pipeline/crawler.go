package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/browser"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

func newCrawler(configuration config.Config) (*crawl.Crawler, error) {
	identities, err := browser.NewIdentities(configuration.ProxyURL, configuration.BrowserIdentities)
	if err != nil {
		return nil, err
	}
	browserClient, err := browser.New(configuration.BrowserURLs, configuration.BrowserToken, configuration.BrowserSettle, browser.Slots{Patchright: configuration.BrowserNodeSlots, Lightpanda: configuration.LightpandaNodeSlots}, identities)
	if err != nil {
		return nil, fmt.Errorf("configure browser service: %w", err)
	}
	browserClient.WithBlockAssets(configuration.BlockAssets)
	extractor, err := newExtractor(configuration, browserClient, identities)
	if err != nil {
		return nil, err
	}
	resolver := fetch.NewResolver(fetch.ResolverOptions{
		Server:      configuration.DNSServer,
		Concurrency: configuration.DNSConcurrency,
		Timeout:     configuration.DNSTimeout,
		CacheTTL:    configuration.DNSCacheTTL,
	})
	registry := fetch.NewRegistry(fetch.RegistryOptions{
		Concurrency: configuration.RegistryConcurrency,
		Timeout:     configuration.RegistryTimeout,
	})
	adLibrary := fetch.NewAdLibrary(fetch.AdLibraryOptions{
		ProxyURL:    configuration.AdLibraryProxyURL,
		Concurrency: configuration.AdLibraryConcurrency,
		Timeout:     configuration.AdLibraryTimeout,
	})
	return crawl.New(extractor.WithResolver(resolver), resolver, registry, adLibrary, browserClient, crawlOptions(configuration)), nil
}

func newExtractor(configuration config.Config, browserClient *browser.Client, identities *browser.Identities) (*fetch.Service, error) {
	httpClient := fetch.NewFollowingHTTPClient(identities.ProxyFor).WithTimeout(configuration.HTTPTimeout)
	capSolverFetcher, captchaTasks, err := capSolver(configuration)
	if err != nil {
		return nil, err
	}
	renderer := browser.NewSolver(browserClient, captchaTasks, httpClient)
	routes := fetch.NewRoutes(configuration.RouteTTL, configuration.ProtectedDomains)
	clearances := fetch.NewClearances(configuration.RouteTTL)
	return fetch.NewService(httpClient, lightpandaFetcher(configuration, browserClient), renderer, capSolverFetcher, routes, clearances).WithProxyFallback(identities), nil
}

func lightpandaFetcher(configuration config.Config, browserClient *browser.Client) fetch.Fetcher {
	if configuration.LightpandaTimeout > 0 {
		return browserClient.Lightpanda(configuration.LightpandaTimeout)
	}
	return nil
}

func crawlOptions(configuration config.Config) crawl.Options {
	return crawl.Options{
		PageTimeout:    configuration.PageTimeout,
		RetryWaitMax:   configuration.RetryWaitMax,
		SiteTimeout:    configuration.SiteTimeout,
		DomainDelayMin: configuration.DomainDelayMin,
		DomainDelayMax: configuration.DomainDelayMax,
		HostLimit:      configuration.HostLimit,
		NoRender:       configuration.NoRender,
		PricingAuto:    configuration.PricingAuto,
		SitemapLazy:    configuration.SitemapLazy,
		SitemapURLs:    configuration.SitemapMaxURLs,
		SitemapFiles:   configuration.SitemapMaxFiles,
		SitemapBudget:  configuration.SitemapBudget,
		NoProbes:       configuration.NoProbes,
		RelevantLinks:  configuration.RelevantLinks,
	}
}

func capSolver(configuration config.Config) (fetch.Fetcher, browser.Tasks, error) {
	api := browser.NewCapSolverAPI(configuration.CapSolverAPIKey, configuration.CapSolverURL, configuration.Debug)
	if api == nil {
		return nil, nil, nil
	}
	proxyURL, err := resolveCapSolverProxy(configuration.CapSolverProxyURL)
	if err != nil {
		return nil, nil, err
	}
	solverHTTP := fetch.NewHTTPClient(proxyURL)
	client, err := browser.NewCapSolver(api, proxyURL, solverHTTP, solverHTTP)
	if err != nil {
		return nil, nil, fmt.Errorf("configure CapSolver: %w", err)
	}
	if client == nil {
		return nil, api, nil
	}
	return client, api, nil
}

func resolveCapSolverProxy(proxyURL string) (string, error) {
	if proxyURL == "" {
		return "", nil
	}
	resolveContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resolved, err := browser.ResolveProxy(resolveContext, proxyURL)
	if err != nil {
		return "", fmt.Errorf("configure CapSolver: %w", err)
	}
	return resolved, nil
}
