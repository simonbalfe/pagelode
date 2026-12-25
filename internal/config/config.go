package config

import (
	"crypto/rand"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/browser"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

type Config struct {
	BrowserURLs          []string
	BrowserToken         string
	BrowserSettle        time.Duration
	BrowserIdentities    int
	BrowserNodeSlots     int
	LightpandaNodeSlots  int
	LightpandaTimeout    time.Duration
	CapSolverAPIKey      string
	CapSolverURL         string
	CapSolverProxyURL    string
	Debug                bool
	ProxyURL             string
	ProtectedDomains     []string
	RouteTTL             time.Duration
	DNSServer            string
	DNSConcurrency       int
	DNSTimeout           time.Duration
	DNSCacheTTL          time.Duration
	RegistryConcurrency  int
	RegistryTimeout      time.Duration
	AdLibraryProxyURL    string
	AdLibraryConcurrency int
	AdLibraryTimeout     time.Duration
	Concurrency          int
	DetectConcurrency    int
	PageTimeout          time.Duration
	RetryWaitMax         time.Duration
	SiteTimeout          time.Duration
	DomainDelayMin       time.Duration
	DomainDelayMax       time.Duration
	HostLimit            int
	MaxAttempts          int
	LLMBaseURL           string
	LLMAPIKey            string
	LLMModel             string
	AuditModels          string
	LLMMaxInputTokens    int
	LLMTimeout           time.Duration
	LLMNoThinking        bool
	LLMProviderSort      string
	HTTPTimeout          time.Duration
	NoRender             bool
	PricingAuto          bool
	SitemapLazy          bool
	SitemapMaxURLs       int
	SitemapMaxFiles      int
	SitemapBudget        time.Duration
	NoProbes             bool
	RelevantLinks        bool
	Shuffle              bool
	BlockAssets          bool
	Format               store.Format
	ParquetBatch         int
	KeepCrawls           int
	APIAddr              string
	PprofAddr            string
	APIKeys              map[string]string
	APIDir               string
	APIURL               string
	APIKey               string
	R2Endpoint           string
	R2AccessKeyID        string
	R2SecretAccessKey    string
	R2Bucket             string
	DatabaseURL          string
	ArchiveInterval      time.Duration
	SlackWebhookURL      string
	SlackBotToken        string
	SlackChannel         string
	TelemetryURL         string
	TelemetryKey         string
}

func Load() (Config, error) {
	var configuration Config
	steps := []func(*Config) error{loadBrowser, loadRouting, loadPacing, loadLLM, loadProxies, loadBrowserURLs, loadCrawlModes, loadRunOptions, loadAPI, loadArchive}
	for _, step := range steps {
		if err := step(&configuration); err != nil {
			return Config{}, err
		}
	}
	return configuration, nil
}

func loadBrowser(configuration *Config) error {
	settleMS, err := integer("PAGELODE_BROWSER_SETTLE_MS", 10_000, 0)
	if err != nil || settleMS > 10_000 {
		return fmt.Errorf("config: PAGELODE_BROWSER_SETTLE_MS must be between 0 and 10000")
	}
	configuration.BrowserSettle = time.Duration(settleMS) * time.Millisecond
	configuration.BrowserToken = os.Getenv("PAGELODE_BROWSER_TOKEN")
	if configuration.BrowserIdentities, err = integer("PAGELODE_BROWSER_IDENTITIES", 4, 1); err != nil {
		return err
	}
	if configuration.BrowserNodeSlots, err = integer("PAGELODE_BROWSER_NODE_SLOTS", 16, 1); err != nil {
		return err
	}
	if configuration.LightpandaNodeSlots, err = integer("PAGELODE_LIGHTPANDA_NODE_SLOTS", 16, 1); err != nil {
		return err
	}
	lightpandaMS, err := integer("PAGELODE_LIGHTPANDA_TIMEOUT_MS", 10_000, 0)
	if err != nil || lightpandaMS > 120_000 || lightpandaMS > 0 && lightpandaMS < 1_000 {
		return fmt.Errorf("config: PAGELODE_LIGHTPANDA_TIMEOUT_MS must be 0 or between 1000 and 120000")
	}
	configuration.LightpandaTimeout = time.Duration(lightpandaMS) * time.Millisecond
	return nil
}

func loadRouting(configuration *Config) error {
	var err error
	if configuration.RouteTTL, err = duration("PAGELODE_ROUTE_TTL", 30*time.Minute); err != nil {
		return err
	}
	configuration.ProtectedDomains = domains(os.Getenv("PAGELODE_PROTECTED_DOMAINS"))
	configuration.DNSServer = os.Getenv("PAGELODE_DNS_SERVER")
	if configuration.DNSConcurrency, err = integer("PAGELODE_DNS_CONCURRENCY", 64, 1); err != nil {
		return err
	}
	if configuration.DNSTimeout, err = duration("PAGELODE_DNS_TIMEOUT", 5*time.Second); err != nil {
		return err
	}
	if configuration.DNSCacheTTL, err = duration("PAGELODE_DNS_CACHE_TTL", 10*time.Minute); err != nil {
		return err
	}
	if configuration.RegistryConcurrency, err = integer("PAGELODE_REGISTRY_CONCURRENCY", 8, 0); err != nil {
		return err
	}
	if configuration.RegistryTimeout, err = duration("PAGELODE_REGISTRY_TIMEOUT", 10*time.Second); err != nil {
		return err
	}
	configuration.AdLibraryProxyURL = os.Getenv("PAGELODE_AD_LIBRARY_PROXY")
	if configuration.AdLibraryConcurrency, err = integer("PAGELODE_AD_LIBRARY_CONCURRENCY", 4, 0); err != nil {
		return err
	}
	configuration.AdLibraryTimeout, err = duration("PAGELODE_AD_LIBRARY_TIMEOUT", 30*time.Second)
	return err
}

func loadPacing(configuration *Config) error {
	var err error
	if configuration.Concurrency, err = integer("PAGELODE_SITE_CONCURRENCY", 50, 1); err != nil {
		return err
	}
	if configuration.DetectConcurrency, err = integer("PAGELODE_DETECT_CONCURRENCY", runtime.NumCPU(), 1); err != nil {
		return err
	}
	if configuration.PageTimeout, err = duration("PAGELODE_PAGE_TIMEOUT", 60*time.Second); err != nil {
		return err
	}
	if configuration.RetryWaitMax, err = duration("PAGELODE_RETRY_WAIT_MAX", 5*time.Second); err != nil {
		return err
	}
	if configuration.SiteTimeout, err = duration("PAGELODE_SITE_TIMEOUT", 90*time.Second); err != nil {
		return err
	}
	if configuration.HTTPTimeout, err = duration("PAGELODE_HTTP_TIMEOUT", 15*time.Second); err != nil {
		return err
	}
	if configuration.DomainDelayMin, err = duration("PAGELODE_DOMAIN_DELAY_MIN", time.Second); err != nil {
		return err
	}
	if configuration.DomainDelayMax, err = duration("PAGELODE_DOMAIN_DELAY_MAX", 2*time.Second); err != nil || configuration.DomainDelayMax < configuration.DomainDelayMin {
		return fmt.Errorf("config: PAGELODE_DOMAIN_DELAY_MAX must be a duration of at least PAGELODE_DOMAIN_DELAY_MIN")
	}
	if configuration.HostLimit, err = integer("PAGELODE_HOST_LIMIT", 20, 1); err != nil {
		return err
	}
	configuration.MaxAttempts, err = integer("PAGELODE_MAX_ATTEMPTS", 3, 1)
	return err
}

func loadLLM(configuration *Config) error {
	var err error
	if configuration.LLMMaxInputTokens, err = integer("PAGELODE_LLM_MAX_INPUT_TOKENS", 3000, 500); err != nil {
		return err
	}
	if configuration.LLMTimeout, err = duration("PAGELODE_LLM_TIMEOUT", 60*time.Second); err != nil {
		return err
	}
	if configuration.LLMNoThinking, err = boolean("PAGELODE_LLM_NO_THINKING"); err != nil {
		return err
	}
	if configuration.LLMProviderSort, err = choice("PAGELODE_LLM_PROVIDER_SORT", "price", "throughput", "latency", "none"); err != nil {
		return err
	}
	return loadLLMEndpoint(configuration)
}

func loadLLMEndpoint(configuration *Config) error {
	configuration.LLMBaseURL = value("PAGELODE_LLM_BASE_URL", "https://openrouter.ai/api/v1")
	configuration.LLMAPIKey = os.Getenv("OPENROUTER_API_KEY")
	configuration.LLMModel = value("PAGELODE_LLM_MODEL", "openai/gpt-4.1-mini")
	configuration.AuditModels = value("PAGELODE_AUDIT_MODELS", "claude-code/opus,pi/deepseek/deepseek-chat")
	if err := validateURL(configuration.LLMBaseURL, "http", "https"); err != nil {
		return fmt.Errorf("config: invalid PAGELODE_LLM_BASE_URL: %w", err)
	}
	return nil
}

func loadProxies(configuration *Config) error {
	configuration.ProxyURL = os.Getenv("PAGELODE_PROXY_URL")
	if configuration.ProxyURL != "" {
		if err := validateProxyURL(configuration.ProxyURL); err != nil {
			return fmt.Errorf("config: invalid PAGELODE_PROXY_URL: %w", err)
		}
	}
	if err := loadCapSolverProxy(configuration); err != nil {
		return err
	}
	configuration.CapSolverAPIKey = os.Getenv("CAPSOLVER_API_KEY")
	configuration.CapSolverURL = value("PAGELODE_CAPSOLVER_URL", "https://api.capsolver.com")
	configuration.Debug = os.Getenv("PAGELODE_DEBUG") == "true"
	if err := validateURL(configuration.CapSolverURL, "http", "https"); err != nil {
		return fmt.Errorf("config: invalid PAGELODE_CAPSOLVER_URL: %w", err)
	}
	return nil
}

func loadCapSolverProxy(configuration *Config) error {
	proxyURL := value("PAGELODE_CAPSOLVER_PROXY_URL", configuration.ProxyURL)
	if proxyURL == "" {
		return nil
	}
	if err := validateProxyURL(proxyURL); err != nil {
		return fmt.Errorf("config: invalid PAGELODE_CAPSOLVER_PROXY_URL: %w", err)
	}
	session, err := freshSession(proxyURL)
	if err != nil {
		return fmt.Errorf("config: PAGELODE_CAPSOLVER_PROXY_URL session: %w", err)
	}
	configuration.CapSolverProxyURL = session
	return nil
}

func validateProxyURL(raw string) error {
	return validateURL(browser.ProxyWithSession(raw, "session"), "http", "https", "socks4", "socks5")
}

func freshSession(raw string) (string, error) {
	if !browser.StickyProxy(raw) {
		return raw, nil
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	id := make([]byte, 10)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	for index, current := range id {
		id[index] = alphabet[int(current)%len(alphabet)]
	}
	return browser.ProxyWithSession(raw, string(id)), nil
}

func loadBrowserURLs(configuration *Config) error {
	configuration.BrowserURLs = List(value("PAGELODE_BROWSER_URL", "http://127.0.0.1:8090"))
	if len(configuration.BrowserURLs) == 0 {
		return fmt.Errorf("config: PAGELODE_BROWSER_URL must list at least one URL")
	}
	for _, browserURL := range configuration.BrowserURLs {
		if err := validateURL(browserURL, "http", "https"); err != nil {
			return fmt.Errorf("config: invalid PAGELODE_BROWSER_URL %q: %w", browserURL, err)
		}
	}
	return nil
}

func loadCrawlModes(configuration *Config) error {
	var err error
	if configuration.NoRender, err = choiceIs("PAGELODE_RENDER", "never", "auto", "never"); err != nil {
		return err
	}
	if configuration.PricingAuto, err = choiceIs("PAGELODE_PRICING_RENDER", "auto", "always", "auto"); err != nil {
		return err
	}
	if configuration.SitemapLazy, err = choiceIs("PAGELODE_SITEMAP", "fallback", "always", "fallback"); err != nil {
		return err
	}
	if configuration.SitemapMaxURLs, err = integer("PAGELODE_SITEMAP_MAX_URLS", 5000, 1); err != nil {
		return err
	}
	if configuration.SitemapMaxFiles, err = integer("PAGELODE_SITEMAP_MAX_FILES", 10, 1); err != nil {
		return err
	}
	if configuration.SitemapBudget, err = duration("PAGELODE_SITEMAP_BUDGET", 15*time.Second); err != nil {
		return err
	}
	if configuration.NoProbes, err = choiceIs("PAGELODE_PROBES", "off", "on", "off"); err != nil {
		return err
	}
	configuration.RelevantLinks, err = choiceIs("PAGELODE_LINKS", "relevant", "all", "relevant")
	return err
}

func loadRunOptions(configuration *Config) error {
	var err error
	if configuration.Shuffle, err = boolean("PAGELODE_SHUFFLE"); err != nil {
		return err
	}
	if configuration.BlockAssets, err = boolean("PAGELODE_BROWSER_BLOCK_ASSETS"); err != nil {
		return err
	}
	if configuration.Format, err = store.ParseFormat(value("PAGELODE_FORMAT", string(store.JSONL))); err != nil {
		return fmt.Errorf("config: PAGELODE_FORMAT: %w", err)
	}
	if configuration.ParquetBatch, err = integer("PAGELODE_PARQUET_BATCH", store.DefaultBatch, 1); err != nil {
		return err
	}
	configuration.KeepCrawls, err = integer("PAGELODE_KEEP_CRAWLS", 0, 0)
	return err
}

func loadAPI(configuration *Config) error {
	configuration.APIAddr = value("PAGELODE_API_ADDR", ":8095")
	configuration.PprofAddr = os.Getenv("PAGELODE_PPROF_ADDR")
	configuration.APIDir = value("PAGELODE_API_DIR", "batches")
	configuration.APIKey = os.Getenv("PAGELODE_API_KEY")
	configuration.APIURL = strings.TrimRight(os.Getenv("PAGELODE_API_URL"), "/")
	if configuration.APIURL != "" {
		if err := validateURL(configuration.APIURL, "http", "https"); err != nil {
			return fmt.Errorf("config: invalid PAGELODE_API_URL: %w", err)
		}
	}
	keys, err := apiKeys(os.Getenv("PAGELODE_API_KEYS"))
	configuration.APIKeys = keys
	return err
}

func loadArchive(configuration *Config) error {
	configuration.R2Endpoint = strings.TrimRight(os.Getenv("PAGELODE_R2_ENDPOINT"), "/")
	configuration.R2AccessKeyID = os.Getenv("PAGELODE_R2_ACCESS_KEY_ID")
	configuration.R2SecretAccessKey = os.Getenv("PAGELODE_R2_SECRET_ACCESS_KEY")
	configuration.R2Bucket = value("PAGELODE_R2_BUCKET", "quickenrich-data")
	configuration.DatabaseURL = os.Getenv("DATABASE_URL")
	configuration.SlackWebhookURL = strings.TrimSpace(os.Getenv("PAGELODE_SLACK_WEBHOOK_URL"))
	if configuration.SlackWebhookURL != "" {
		if err := validateURL(configuration.SlackWebhookURL, "https", "http"); err != nil {
			return fmt.Errorf("config: invalid PAGELODE_SLACK_WEBHOOK_URL: %w", err)
		}
	}
	configuration.SlackBotToken = strings.TrimSpace(os.Getenv("PAGELODE_SLACK_BOT_TOKEN"))
	configuration.SlackChannel = strings.TrimSpace(os.Getenv("PAGELODE_SLACK_CHANNEL"))
	configuration.TelemetryURL = strings.TrimSpace(os.Getenv("PAGELODE_TELEMETRY_URL"))
	if configuration.TelemetryURL != "" {
		if err := validateURL(configuration.TelemetryURL, "https", "http"); err != nil {
			return fmt.Errorf("config: invalid PAGELODE_TELEMETRY_URL: %w", err)
		}
	}
	configuration.TelemetryKey = strings.TrimSpace(os.Getenv("PAGELODE_TELEMETRY_KEY"))
	if configuration.R2Endpoint != "" {
		if err := validateURL(configuration.R2Endpoint, "https", "http"); err != nil {
			return fmt.Errorf("config: invalid PAGELODE_R2_ENDPOINT: %w", err)
		}
		if configuration.R2AccessKeyID == "" || configuration.R2SecretAccessKey == "" {
			return fmt.Errorf("config: PAGELODE_R2_ENDPOINT needs PAGELODE_R2_ACCESS_KEY_ID and PAGELODE_R2_SECRET_ACCESS_KEY")
		}
	}
	var err error
	configuration.ArchiveInterval, err = duration("PAGELODE_ARCHIVE_INTERVAL", 5*time.Minute)
	return err
}

func apiKeys(raw string) (map[string]string, error) {
	keys := map[string]string{}
	for _, entry := range List(raw) {
		name, key, found := strings.Cut(entry, ":")
		name, key = strings.TrimSpace(name), strings.TrimSpace(key)
		if !found || name == "" || len(key) < 32 {
			return nil, fmt.Errorf("config: PAGELODE_API_KEYS entries must be name:key with a key of at least 32 characters")
		}
		keys[name] = key
	}
	return keys, nil
}
