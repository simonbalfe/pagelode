package fetch

type Provider string

const (
	ProviderTLS        Provider = "tls"
	ProviderLightpanda Provider = "lightpanda"
	ProviderPatchright Provider = "patchright"
	ProviderCapSolver  Provider = "capsolver"
	ProviderReplay     Provider = "replay"
	ProviderPlain      Provider = "plain"
)

type ContentType string

const (
	ContentHTML    ContentType = "html"
	ContentText    ContentType = "text"
	ContentPDF     ContentType = "pdf"
	ContentUnknown ContentType = "unknown"
)

type Cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain,omitempty"`
	Path     string  `json:"path,omitempty"`
	Expires  float64 `json:"expires,omitempty"`
	HTTPOnly bool    `json:"http_only,omitempty"`
	Secure   bool    `json:"secure,omitempty"`
	SameSite string  `json:"same_site,omitempty"`
}

type Session struct {
	UserAgent string            `json:"user_agent,omitempty"`
	Cookies   []Cookie          `json:"cookies,omitempty"`
	ProxyURL  string            `json:"-"`
	Headers   map[string]string `json:"-"`
}

func (s Session) Replayable() bool {
	return s.ProxyURL != "" && len(s.Headers) > 0 && len(s.Cookies) > 0
}

type Document struct {
	Provider      Provider
	StatusCode    int
	FinalURL      string
	Title         string
	HTML          string
	Text          string
	Body          []byte
	Type          ContentType
	Headers       map[string]string
	Challenge     *Challenge
	Session       Session
	Traffic       *Capture
	ExploredURLs  []string
	RedirectChain []string
	Variants      []Variant
	Verdict       *Verdict
}

type Variant struct {
	Label string `json:"label"`
	HTML  string `json:"html"`
}

type ChallengeVendor string

const (
	ChallengeCloudflare ChallengeVendor = "cloudflare"
	ChallengeDataDome   ChallengeVendor = "datadome"
	ChallengeRecaptcha  ChallengeVendor = "recaptcha"
	ChallengeHCaptcha   ChallengeVendor = "hcaptcha"
	ChallengeTurnstile  ChallengeVendor = "turnstile"
)

type Challenge struct {
	Vendor     ChallengeVendor `json:"vendor"`
	URL        string          `json:"url,omitempty"`
	SiteKey    string          `json:"sitekey,omitempty"`
	DataS      string          `json:"data_s,omitempty"`
	Version    string          `json:"version,omitempty"`
	Enterprise bool            `json:"enterprise,omitempty"`
}
