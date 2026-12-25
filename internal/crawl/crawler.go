package crawl

import (
	"context"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/model"
)

type Input struct {
	CompanyID string
	Website   string
	Attempt   int
}

type Output struct {
	Site   model.Site
	Pages  []model.Page
	Links  []model.Link
	Robots string
	LLMs   string
	RSS    string
}

type Toggler interface {
	Toggles(ctx context.Context, url string, session fetch.Session) (fetch.Document, []model.Variant, error)
}

type Options struct {
	PageTimeout    time.Duration
	RetryWaitMax   time.Duration
	SiteTimeout    time.Duration
	DomainDelayMin time.Duration
	DomainDelayMax time.Duration
	HostLimit      int
	NoRender       bool
	PricingAuto    bool
	SitemapLazy    bool
	SitemapURLs    int
	SitemapFiles   int
	SitemapBudget  time.Duration
	NoProbes       bool
	RelevantLinks  bool
}

type Crawler struct {
	extractor *fetch.Service
	resolver  *fetch.Resolver
	registry  *fetch.Registry
	adLibrary *fetch.AdLibrary
	toggler   Toggler
	options   Options
	mu        sync.Mutex
	domains   map[string]*domainGate
	hosts     map[string]*hostSlots
}

func New(extractor *fetch.Service, resolver *fetch.Resolver, registry *fetch.Registry, adLibrary *fetch.AdLibrary, toggler Toggler, options Options) *Crawler {
	return &Crawler{
		extractor: extractor,
		resolver:  resolver,
		registry:  registry,
		adLibrary: adLibrary,
		toggler:   toggler,
		options:   withDefaults(options),
		domains:   make(map[string]*domainGate),
		hosts:     make(map[string]*hostSlots),
	}
}

func withDefaults(options Options) Options {
	if options.PageTimeout <= 0 {
		options.PageTimeout = 60 * time.Second
	}
	if options.DomainDelayMin == 0 && options.DomainDelayMax == 0 {
		options.DomainDelayMin, options.DomainDelayMax = time.Second, 2*time.Second
	}
	if options.DomainDelayMin < 0 {
		options.DomainDelayMin = 0
	}
	if options.DomainDelayMax < options.DomainDelayMin {
		options.DomainDelayMax = options.DomainDelayMin
	}
	if options.HostLimit <= 0 {
		options.HostLimit = 20
	}
	if options.SitemapURLs <= 0 {
		options.SitemapURLs = 5000
	}
	if options.SitemapFiles <= 0 {
		options.SitemapFiles = 10
	}
	if options.SitemapBudget <= 0 {
		options.SitemapBudget = 15 * time.Second
	}
	if options.RetryWaitMax <= 0 {
		options.RetryWaitMax = 5 * time.Second
	}
	if options.SiteTimeout <= 0 {
		options.SiteTimeout = 90 * time.Second
	}
	return options
}
