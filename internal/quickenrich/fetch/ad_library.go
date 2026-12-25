package fetch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	http "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

const (
	adLibraryHome      = "https://www.facebook.com/"
	adLibraryGraphQL   = "https://www.facebook.com/api/graphql/"
	adLibraryDocID     = "25464068859919530"
	adLibraryQueryName = "AdLibrarySearchPaginationQuery"
	adLibraryRateCode  = 1675004
	adLibraryPageSize  = 30
	adLibraryAttempts  = 3
	maxAdLibraryBody   = 8 << 20
	adLibraryAgent     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36"
	adLibraryCHUA      = `"Chromium";v="146", "Not-A.Brand";v="24", "Google Chrome";v="146"`
)

var errAdLibraryRateLimited = errors.New("ad library rate limited")

var adLibraryTokens = map[string]*regexp.Regexp{
	"lsd":         regexp.MustCompile(`"LSD",\[\],\{"token":"([^"]+)"`),
	"__spin_r":    regexp.MustCompile(`"__spin_r":(\d+)`),
	"__spin_t":    regexp.MustCompile(`"__spin_t":(\d+)`),
	"__spin_b":    regexp.MustCompile(`"__spin_b":"([^"]+)"`),
	"__hsi":       regexp.MustCompile(`"hsi":"(\d+)"`),
	"__hs":        regexp.MustCompile(`"__hs":"([^"]+)"`),
	"__dyn":       regexp.MustCompile(`"__dyn":"([^"]+)"`),
	"__csr":       regexp.MustCompile(`"__csr":"([^"]+)"`),
	"__hsdp":      regexp.MustCompile(`"__hsdp":"([^"]+)"`),
	"__hblp":      regexp.MustCompile(`"__hblp":"([^"]+)"`),
	"__comet_req": regexp.MustCompile(`"__comet_req":(\d+)`),
	"fb_dtsg":     regexp.MustCompile(`"DTSGInitialData",\[\],\{"token":"([^"]+)"`),
	"v":           regexp.MustCompile(`"v"\s*:\s*"([a-f0-9]{4,10})"`),
	"asbd":        regexp.MustCompile(`"asbd_id"\s*:\s*"?(\d+)"?`),
	"jazoest":     regexp.MustCompile(`"jazoest["\s:]+(\d+)`),
}

type AdLibraryOptions struct {
	ProxyURL    string
	Concurrency int
	Timeout     time.Duration
}

type LibraryAd struct {
	ID        string
	PageName  string
	StartDate time.Time
	Links     []string
}

type AdLibrary struct {
	options  AdLibraryOptions
	slots    chan struct{}
	sessions chan *adLibrarySession
}

type adLibrarySession struct {
	client   tlsclient.HttpClient
	tokens   map[string]string
	requests int
}

func NewAdLibrary(options AdLibraryOptions) *AdLibrary {
	if options.ProxyURL == "" || options.Concurrency <= 0 {
		return nil
	}
	return &AdLibrary{
		options:  options,
		slots:    make(chan struct{}, options.Concurrency),
		sessions: make(chan *adLibrarySession, options.Concurrency),
	}
}

func AdLibraryURL(id string) string {
	return "https://www.facebook.com/ads/library/?id=" + url.QueryEscape(id)
}

func AdLibrarySearchURL(query string) string {
	return "https://www.facebook.com/ads/library/?active_status=active&ad_type=all&country=ALL&q=" + url.QueryEscape(query)
}

func (a *AdLibrary) ActiveAds(ctx context.Context, query string) ([]LibraryAd, error) {
	select {
	case a.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-a.slots }()
	var failures []error
	for range adLibraryAttempts {
		session, err := a.session(ctx)
		if err == nil {
			var ads []LibraryAd
			ads, err = session.search(ctx, query)
			if err == nil {
				a.release(session)
				return ads, nil
			}
			session.client.CloseIdleConnections()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		failures = append(failures, err)
	}
	return nil, fmt.Errorf("ad library %q: %w", query, errors.Join(failures...))
}

func (a *AdLibrary) session(ctx context.Context) (*adLibrarySession, error) {
	select {
	case session := <-a.sessions:
		return session, nil
	default:
	}
	client, err := tlsclient.NewHttpClient(tlsclient.NewNoopLogger(),
		tlsclient.WithClientProfile(profiles.Chrome_146),
		tlsclient.WithCookieJar(tlsclient.NewCookieJar()),
		tlsclient.WithTimeoutMilliseconds(int(a.options.Timeout.Milliseconds())),
		tlsclient.WithProxyUrl(a.options.ProxyURL),
	)
	if err != nil {
		return nil, fmt.Errorf("ad library client: %w", err)
	}
	session := &adLibrarySession{client: client}
	if err := session.bootstrap(ctx); err != nil {
		client.CloseIdleConnections()
		return nil, err
	}
	return session, nil
}

func (a *AdLibrary) release(session *adLibrarySession) {
	select {
	case a.sessions <- session:
	default:
		session.client.CloseIdleConnections()
	}
}

func (s *adLibrarySession) bootstrap(ctx context.Context) error {
	home, err := url.Parse(adLibraryHome)
	if err != nil {
		return err
	}
	s.client.SetCookies(home, []*http.Cookie{{Name: "wd", Value: "1920x1080"}, {Name: "dpr", Value: "1"}})
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, adLibraryHome, nil)
	if err != nil {
		return err
	}
	setAdLibraryHeaders(request.Header, [][2]string{
		{"accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8"},
		{"accept-language", "en-US,en;q=0.9"},
		{"cache-control", "max-age=0"},
		{"sec-fetch-dest", "document"},
		{"sec-fetch-mode", "navigate"},
		{"sec-fetch-site", "none"},
		{"sec-fetch-user", "?1"},
		{"upgrade-insecure-requests", "1"},
	})
	body, status, err := s.do(request)
	if err != nil {
		return fmt.Errorf("ad library bootstrap: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("ad library bootstrap: http %d", status)
	}
	s.tokens = make(map[string]string, len(adLibraryTokens))
	for name, pattern := range adLibraryTokens {
		if match := pattern.FindSubmatch(body); match != nil {
			s.tokens[name] = string(match[1])
		}
	}
	if s.tokens["lsd"] == "" {
		return errors.New("ad library bootstrap: no lsd token")
	}
	return nil
}

func (s *adLibrarySession) search(ctx context.Context, query string) ([]LibraryAd, error) {
	form, err := s.payload(query)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, adLibraryGraphQL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	setAdLibraryHeaders(request.Header, [][2]string{
		{"accept", "*/*"},
		{"accept-language", "en-US,en;q=0.9"},
		{"content-type", "application/x-www-form-urlencoded"},
		{"origin", "https://www.facebook.com"},
		{"referer", AdLibrarySearchURL(query)},
		{"sec-fetch-dest", "empty"},
		{"sec-fetch-mode", "cors"},
		{"sec-fetch-site", "same-origin"},
		{"x-asbd-id", s.token("asbd", "359341")},
		{"x-fb-friendly-name", adLibraryQueryName},
		{"x-fb-lsd", s.tokens["lsd"]},
	})
	body, status, err := s.do(request)
	if err != nil {
		return nil, fmt.Errorf("ad library search: %w", err)
	}
	if status == http.StatusTooManyRequests {
		return nil, errAdLibraryRateLimited
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("ad library search: http %d", status)
	}
	return parseAdLibrary(body)
}

func (s *adLibrarySession) do(request *http.Request) ([]byte, int, error) {
	response, err := s.client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAdLibraryBody))
	if err != nil {
		return nil, 0, err
	}
	return body, response.StatusCode, nil
}

func (s *adLibrarySession) payload(query string) (url.Values, error) {
	s.requests++
	variables, err := json.Marshal(map[string]any{
		"activeStatus":           "ACTIVE",
		"adType":                 "ALL",
		"bylines":                []string{},
		"collationToken":         newAdLibraryID(),
		"contentLanguages":       []string{},
		"countries":              []string{"ALL"},
		"excludedIDs":            []string{},
		"first":                  adLibraryPageSize,
		"isTargetedCountry":      false,
		"location":               nil,
		"mediaType":              "ALL",
		"multiCountryFilterMode": nil,
		"pageIDs":                []string{},
		"potentialReachInput":    []string{},
		"publisherPlatforms":     []string{},
		"queryString":            query,
		"regions":                []string{},
		"searchType":             "KEYWORD_UNORDERED",
		"sessionID":              newAdLibraryID(),
		"source":                 nil,
		"startDate":              nil,
		"v":                      s.token("v", "fbece7"),
		"viewAllPageID":          "0",
		"sortData":               map[string]string{"direction": "DESCENDING", "mode": "SORT_BY_TOTAL_IMPRESSIONS"},
	})
	if err != nil {
		return nil, err
	}
	lsd := s.tokens["lsd"]
	now := time.Now()
	form := url.Values{
		"av":                       {"0"},
		"__aaid":                   {"0"},
		"__user":                   {"0"},
		"__a":                      {"1"},
		"__req":                    {strconv.FormatInt(int64(s.requests), 36)},
		"__hs":                     {s.token("__hs", "")},
		"dpr":                      {"1"},
		"__ccg":                    {"GOOD"},
		"__rev":                    {s.token("__spin_r", "")},
		"__s":                      {randomAdLibraryHex(3) + ":" + randomAdLibraryHex(3) + ":" + randomAdLibraryHex(3)},
		"__hsi":                    {s.token("__hsi", strconv.FormatInt(now.UnixMilli(), 10))},
		"__comet_req":              {s.token("__comet_req", "94")},
		"lsd":                      {lsd},
		"jazoest":                  {s.token("jazoest", adLibraryJazoest(lsd))},
		"__spin_r":                 {s.token("__spin_r", "")},
		"__spin_b":                 {s.token("__spin_b", "trunk")},
		"__spin_t":                 {s.token("__spin_t", strconv.FormatInt(now.Unix(), 10))},
		"__jssesw":                 {"1"},
		"fb_api_caller_class":      {"RelayModern"},
		"fb_api_req_friendly_name": {adLibraryQueryName},
		"server_timestamps":        {"true"},
		"variables":                {string(variables)},
		"doc_id":                   {adLibraryDocID},
	}
	for _, name := range []string{"__dyn", "__csr", "fb_dtsg", "__hsdp", "__hblp"} {
		if value := s.tokens[name]; value != "" {
			form.Set(name, value)
		}
	}
	return form, nil
}

func (s *adLibrarySession) token(name string, fallback string) string {
	if value := s.tokens[name]; value != "" {
		return value
	}
	return fallback
}

type adLibraryCreative struct {
	LinkURL string `json:"link_url"`
	Caption string `json:"caption"`
}

type adLibraryResult struct {
	ID        string `json:"ad_archive_id"`
	PageName  string `json:"page_name"`
	StartDate int64  `json:"start_date"`
	Snapshot  struct {
		adLibraryCreative
		Cards []adLibraryCreative `json:"cards"`
	} `json:"snapshot"`
}

func parseAdLibrary(body []byte) ([]LibraryAd, error) {
	var response struct {
		Errors []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
		Data *struct {
			Main struct {
				Results struct {
					Edges []struct {
						Node struct {
							Collated []adLibraryResult `json:"collated_results"`
						} `json:"node"`
					} `json:"edges"`
				} `json:"search_results_connection"`
			} `json:"ad_library_main"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(body), "for (;;);")), &response); err != nil {
		return nil, fmt.Errorf("ad library decode: %w", err)
	}
	for _, failure := range response.Errors {
		if failure.Code == adLibraryRateCode || strings.Contains(strings.ToLower(failure.Message), "rate limit") {
			return nil, errAdLibraryRateLimited
		}
	}
	if response.Data == nil {
		return nil, fmt.Errorf("ad library errors: %+v", response.Errors)
	}
	var ads []LibraryAd
	seen := map[string]bool{}
	for _, edge := range response.Data.Main.Results.Edges {
		for _, result := range edge.Node.Collated {
			if result.ID == "" || seen[result.ID] {
				continue
			}
			seen[result.ID] = true
			ad := LibraryAd{ID: result.ID, PageName: result.PageName}
			if result.StartDate > 0 {
				ad.StartDate = time.Unix(result.StartDate, 0).UTC()
			}
			for _, creative := range append([]adLibraryCreative{result.Snapshot.adLibraryCreative}, result.Snapshot.Cards...) {
				ad.Links = appendLink(ad.Links, creative.LinkURL)
				ad.Links = appendLink(ad.Links, creative.Caption)
			}
			ads = append(ads, ad)
		}
	}
	return ads, nil
}

func appendLink(links []string, link string) []string {
	link = strings.TrimSpace(link)
	if link == "" {
		return links
	}
	for _, existing := range links {
		if existing == link {
			return links
		}
	}
	return append(links, link)
}

func (ad LibraryAd) LinkTo(domain string) string {
	domain = strings.TrimPrefix(strings.ToLower(domain), "www.")
	for _, link := range ad.Links {
		host := adLinkHost(link)
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return link
		}
	}
	return ""
}

func adLinkHost(link string) string {
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	parsed, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if strings.HasSuffix(parsed.Hostname(), "l.facebook.com") {
		if target := parsed.Query().Get("u"); target != "" {
			return adLinkHost(target)
		}
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

func setAdLibraryHeaders(header http.Header, headers [][2]string) {
	headers = append(headers,
		[2]string{"sec-ch-ua", adLibraryCHUA},
		[2]string{"sec-ch-ua-mobile", "?0"},
		[2]string{"sec-ch-ua-platform", `"macOS"`},
		[2]string{"user-agent", adLibraryAgent},
	)
	order := make([]string, 0, len(headers))
	for _, pair := range headers {
		header.Set(pair[0], pair[1])
		order = append(order, pair[0])
	}
	header[http.HeaderOrderKey] = order
}

func adLibraryJazoest(lsd string) string {
	sum := 0
	for _, char := range lsd {
		sum += int(char)
	}
	return "2" + strconv.Itoa(sum)
}

func randomAdLibraryHex(size int) string {
	buffer := make([]byte, size)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

func newAdLibraryID() string {
	buffer := make([]byte, 16)
	_, _ = rand.Read(buffer)
	buffer[6] = buffer[6]&0x0f | 0x40
	buffer[8] = buffer[8]&0x3f | 0x80
	encoded := hex.EncodeToString(buffer)
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}
