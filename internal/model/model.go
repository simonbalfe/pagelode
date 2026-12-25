package model

import "time"

type Status string

const (
	StatusInProgress          Status = "in_progress"
	StatusPagesCrawled        Status = "pages_crawled"
	StatusDetected            Status = "detected"
	StatusDead                Status = "dead"
	StatusParked              Status = "parked"
	StatusBlocked             Status = "blocked"
	StatusRedirectedUnrelated Status = "redirected_unrelated"
	StatusError               Status = "error"
)

type RedirectType string

const (
	RedirectNone           RedirectType = "none"
	RedirectSameSite       RedirectType = "same_site"
	RedirectSameDomainPath RedirectType = "same_domain_path"
	RedirectOtherDomain    RedirectType = "other_domain"
)

const (
	PageHome         = "home"
	PageHomeOriginal = "home_original"
	PageAbout        = "about"
	PageTeam         = "team"
	PageProducts     = "products_services"
	PageContact      = "contact"
	PageOffices      = "offices_locations"
	PagePricing      = "pricing"
	PageCaseStudies  = "case_studies"
	PagePartners     = "partners"
	PageIntegrations = "integrations"
	PageIndustries   = "industries"
	PageTrust        = "trust_security_legal"
	PageCareers      = "careers"
	PageReviews      = "reviews_testimonials"
	PageNews         = "news_press"
)

var PageTypes = []string{PageAbout, PageTeam, PageProducts, PageContact, PageOffices, PagePricing, PageCaseStudies, PagePartners, PageIntegrations, PageIndustries, PageTrust, PageCareers, PageReviews, PageNews}

const (
	FetchHTTP     = "http"
	FetchHeadless = "headless"
)

const (
	RegionHeader  = "header"
	RegionNav     = "nav"
	RegionFooter  = "footer"
	RegionBody    = "body"
	RegionSitemap = "sitemap"
)

const (
	MatchURL    = "url"
	MatchAnchor = "anchor"
	MatchBoth   = "both"
)

type Site struct {
	CompanyID       string        `json:"company_id"`
	Website         string        `json:"website"`
	CrawlID         string        `json:"current_crawl_id"`
	CrawlStatus     Status        `json:"crawl_status"`
	CrawlAttempts   int           `json:"crawl_attempts"`
	LastError       string        `json:"last_error,omitempty"`
	LLMCostUSD      float64       `json:"llm_cost_usd,omitempty"`
	CrawlStartedAt  time.Time     `json:"crawl_started_at"`
	CrawlFinishedAt *time.Time    `json:"crawl_finished_at,omitempty"`
	DetectedAt      *time.Time    `json:"detected_at,omitempty"`
	NextCrawlAt     *time.Time    `json:"next_crawl_at,omitempty"`
	IsLive          *bool         `json:"is_live"`
	HTTPStatus      int           `json:"http_status,omitempty"`
	FinalURL        string        `json:"final_url,omitempty"`
	FinalDomain     string        `json:"final_domain,omitempty"`
	RedirectType    RedirectType  `json:"redirect_type,omitempty"`
	IsParkedDomain  *bool         `json:"is_parked_domain"`
	ParkedVendor    string        `json:"parked_vendor,omitempty"`
	IsPlaceholder   bool          `json:"is_placeholder"`
	HasJSRendering  *bool         `json:"has_js_rendering"`
	HasAntibot      *bool         `json:"has_antibot_software"`
	AntibotVendor   string        `json:"antibot_vendor,omitempty"`
	Blocked         bool          `json:"blocked"`
	RenderSkipped   bool          `json:"render_skipped,omitempty"`
	SiteTimeout     bool          `json:"site_timeout,omitempty"`
	HasCloudflare   *bool         `json:"has_cloudflare"`
	PagesFound      int           `json:"pages_found"`
	PagesCrawled    int           `json:"pages_crawled"`
	SiteLanguage    string        `json:"site_language,omitempty"`
	EnglishURL      string        `json:"english_url,omitempty"`
	NameServers     []string      `json:"name_servers,omitempty"`
	Addresses       []string      `json:"ip_addresses,omitempty"`
	MailDNS         *MailDNS      `json:"mail_dns,omitempty"`
	Registration    *Registration `json:"registration,omitempty"`
	AdLibraries     []AdLibrary   `json:"ad_libraries,omitempty"`
	Evidence        []Evidence    `json:"phase1_evidence,omitempty"`
}

type Registration struct {
	Domain string    `json:"domain"`
	Date   time.Time `json:"date"`
	Source string    `json:"source"`
	URL    string    `json:"url"`
}

type AdLibrary struct {
	Library   string      `json:"library"`
	Query     string      `json:"query"`
	URL       string      `json:"url"`
	CheckedAt time.Time   `json:"checked_at"`
	Results   int         `json:"results"`
	Ads       []LibraryAd `json:"ads"`
	Error     string      `json:"error,omitempty"`
}

type LibraryAd struct {
	ID        string    `json:"id"`
	PageName  string    `json:"page_name"`
	StartDate time.Time `json:"start_date"`
	LinkURL   string    `json:"link_url"`
	URL       string    `json:"url"`
}

func (s Site) Detectable() bool {
	return s.CrawlStatus == StatusPagesCrawled || s.CrawlStatus == StatusDetected
}

type MailDNS struct {
	Domain string   `json:"domain"`
	MX     []string `json:"mx"`
	TXT    []string `json:"txt"`
	DMARC  []string `json:"dmarc"`
}

type Page struct {
	PageID          string            `json:"page_id"`
	CompanyID       string            `json:"company_id"`
	CrawlID         string            `json:"crawl_id"`
	PageType        string            `json:"page_type"`
	PageTypes       []string          `json:"page_types,omitempty"`
	RequestedURL    string            `json:"requested_url"`
	FinalURL        string            `json:"final_url,omitempty"`
	HTTPStatus      int               `json:"http_status,omitempty"`
	FetchMethod     string            `json:"fetch_method"`
	FetchMS         int64             `json:"fetch_ms"`
	Title           string            `json:"title,omitempty"`
	MetaDescription string            `json:"meta_description,omitempty"`
	Markdown        string            `json:"markdown,omitempty"`
	HTMLPath        string            `json:"html_path,omitempty"`
	ResponseHeaders map[string]string `json:"response_headers,omitempty"`
	RedirectChain   []string          `json:"redirect_chain,omitempty"`
	Cookies         []string          `json:"cookies,omitempty"`
	ScriptHosts     []string          `json:"script_hosts,omitempty"`
	WordCount       int               `json:"word_count"`
	ContentHash     string            `json:"content_hash,omitempty"`
	Language        string            `json:"language,omitempty"`
	Error           string            `json:"error,omitempty"`
	FetchedAt       time.Time         `json:"fetched_at"`
	HTML            string            `json:"-"`
	RawHTML         string            `json:"-"`
	Variants        []Variant         `json:"-"`
}

type Variant struct {
	Label string `json:"label"`
	HTML  string `json:"html"`
}

type Link struct {
	CompanyID        string     `json:"company_id"`
	CrawlID          string     `json:"crawl_id"`
	SourceURL        string     `json:"source_url"`
	SourcePageType   string     `json:"source_page_type"`
	HrefRaw          string     `json:"href_raw"`
	URLNormalized    string     `json:"url_normalized"`
	LinkDomain       string     `json:"link_domain,omitempty"`
	IsInternal       bool       `json:"is_internal"`
	AnchorText       string     `json:"anchor_text,omitempty"`
	Region           string     `json:"region"`
	MatchedPageTypes []string   `json:"matched_page_types,omitempty"`
	MatchSource      string     `json:"match_source,omitempty"`
	MatchedKeywords  []string   `json:"matched_keywords,omitempty"`
	SelectedForCrawl bool       `json:"selected_for_crawl"`
	SeenOnPages      int        `json:"seen_on_pages"`
	DiscoveredAt     time.Time  `json:"discovered_at"`
	Lastmod          *time.Time `json:"lastmod,omitempty"`
	MenuGroup        string     `json:"-"`
}

type Confidence string

const (
	ConfidenceLow    Confidence = "low"
	ConfidenceMedium Confidence = "medium"
	ConfidenceHigh   Confidence = "high"
)

func (c Confidence) Rank() int {
	switch c {
	case ConfidenceHigh:
		return 3
	case ConfidenceMedium:
		return 2
	case ConfidenceLow:
		return 1
	}
	return 0
}

type Method string

const (
	MethodCode     Method = "code"
	MethodLink     Method = "link"
	MethodText     Method = "text"
	MethodLLM      Method = "llm"
	MethodExternal Method = "external"
	MethodDerived  Method = "derived"
)

func (m Method) Rank() int {
	switch m {
	case MethodCode:
		return 6
	case MethodLink:
		return 5
	case MethodText:
		return 4
	case MethodLLM:
		return 3
	case MethodExternal:
		return 2
	case MethodDerived:
		return 1
	}
	return 0
}

type Proof struct {
	URL            string `json:"url,omitempty"`
	Snippet        string `json:"snippet,omitempty"`
	Rule           string `json:"rule,omitempty"`
	Matched        string `json:"matched,omitempty"`
	SourceURL      string `json:"source_url,omitempty"`
	SourcePageType string `json:"source_page_type,omitempty"`
	Region         string `json:"region,omitempty"`
}

type Evidence struct {
	CompanyID       string     `json:"company_id"`
	Attribute       string     `json:"attribute"`
	CrawlID         string     `json:"crawl_id"`
	Confidence      Confidence `json:"confidence"`
	Method          Method     `json:"method"`
	Evidence        []Proof    `json:"evidence"`
	NullReason      string     `json:"null_reason,omitempty"`
	DetectorVersion string     `json:"detector_version"`
	ComputedAt      time.Time  `json:"computed_at"`
}

type Snapshot struct {
	Site  Site
	Pages []Page
	Links []Link
	RSS   string
}

func (s Snapshot) PagesOfType(pageType string) []Page {
	var pages []Page
	for _, page := range s.Pages {
		if page.PageType == pageType {
			pages = append(pages, page)
			continue
		}
		for _, other := range page.PageTypes {
			if other == pageType {
				pages = append(pages, page)
				break
			}
		}
	}
	return pages
}
