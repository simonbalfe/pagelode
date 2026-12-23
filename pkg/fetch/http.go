package fetch

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	stdhttp "net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	http "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

const (
	maxResponseBytes       = 12 << 20
	maxPDFBytes            = 64 << 20
	maxConcurrentLocations = 8
	userAgent              = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36"
	clientHintBrands       = `"Not;A=Brand";v="8", "Chromium";v="150", "Google Chrome";v="150"`
	maxRedirects           = 10
	DefaultHTTPTimeout     = 30 * time.Second
)

type HTTPClient struct {
	proxyURL  string
	current   func(host string) string
	timeout   time.Duration
	stdOnce   sync.Once
	stdClient *stdhttp.Client
}

type Form struct {
	Method  string
	Action  string
	Values  url.Values
	Referer string
}

func NewHTTPClient(proxyURL string) *HTTPClient {
	return &HTTPClient{proxyURL: proxyURL}
}

func NewFollowingHTTPClient(current func(host string) string) *HTTPClient {
	return &HTTPClient{current: current}
}

func (c *HTTPClient) WithTimeout(timeout time.Duration) *HTTPClient {
	c.timeout = timeout
	return c
}

func (c *HTTPClient) Fetch(ctx context.Context, targetURL string, session Session) (Document, error) {
	parsedTargetURL, err := url.Parse(targetURL)
	if err != nil {
		return Document{}, fmt.Errorf("http fetch: parse target URL: %w", err)
	}
	if c.resolvedProxy(parsedTargetURL, session) == "" && !session.Replayable() && len(session.Cookies) == 0 {
		return c.fetchStd(ctx, parsedTargetURL, session)
	}
	chain := []string{targetURL}
	clients := c.clients(parsedTargetURL, session, func(scheme string) tlsclient.HttpClientOption {
		return tlsclient.WithCustomRedirectFunc(func(request *http.Request, _ []*http.Request) error {
			if !strings.EqualFold(request.URL.Scheme, scheme) {
				return http.ErrUseLastResponse
			}
			if len(chain) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			chain = append(chain, request.URL.String())
			return nil
		})
	})
	defer clients.CloseIdleConnections()

	effectiveUserAgent := userAgent
	if session.UserAgent != "" {
		effectiveUserAgent = session.UserAgent
	}
	current := parsedTargetURL
	var response *http.Response
	for {
		client, err := clients.get(current.Scheme)
		if err != nil {
			return Document{}, err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
		if err != nil {
			return Document{}, fmt.Errorf("http fetch: create request: %w", err)
		}
		request.Header = requestHeaders(effectiveUserAgent, session)
		response, err = client.Do(request)
		if err != nil {
			return Document{}, fmt.Errorf("http fetch: request: %w", err)
		}
		next, ok := schemeChange(response)
		if !ok {
			break
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes))
		_ = response.Body.Close()
		if len(chain) >= maxRedirects {
			return Document{}, fmt.Errorf("http fetch: request: Get %q: stopped after %d redirects", next.String(), maxRedirects)
		}
		chain = append(chain, next.String())
		current = next
	}
	body, err := readBody(response.Body, response.Header.Get("content-type"))
	if err != nil {
		return Document{}, err
	}

	finalURL := current.String()
	if response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String()
	}
	parsedFinalURL, err := url.Parse(finalURL)
	if err != nil {
		return Document{}, fmt.Errorf("http fetch: parse final URL: %w", err)
	}
	document := responseDocument(ProviderTLS, response.StatusCode, parsedFinalURL, response.Header.Get("content-type"), responseHeaders(response.Header), body)
	document.Session = Session{
		UserAgent: effectiveUserAgent,
		Cookies:   portableCookies(clients.jar.Cookies(parsedFinalURL), parsedFinalURL.Hostname()),
	}
	document.RedirectChain = chain
	return document, nil
}

func (c *HTTPClient) resolvedProxy(target *url.URL, session Session) string {
	proxyURL := c.proxyURL
	if c.current != nil {
		proxyURL = c.current(target.Hostname())
	}
	if session.ProxyURL != "" {
		proxyURL = session.ProxyURL
	}
	return proxyURL
}

func (c *HTTPClient) pooledStdClient() *stdhttp.Client {
	c.stdOnce.Do(func() {
		timeout := c.timeout
		if timeout <= 0 {
			timeout = DefaultHTTPTimeout
		}
		transport := &stdhttp.Transport{
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          4000,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			ForceAttemptHTTP2:     true,
		}
		c.stdClient = &stdhttp.Client{
			Transport: transport,
			Timeout:   timeout,
			CheckRedirect: func(_ *stdhttp.Request, _ []*stdhttp.Request) error {
				return stdhttp.ErrUseLastResponse
			},
		}
	})
	return c.stdClient
}

func (c *HTTPClient) fetchStd(ctx context.Context, parsedTargetURL *url.URL, session Session) (Document, error) {
	client := c.pooledStdClient()
	effectiveUserAgent := userAgent
	if session.UserAgent != "" {
		effectiveUserAgent = session.UserAgent
	}
	chain := []string{parsedTargetURL.String()}
	current := parsedTargetURL
	var cookies []*stdhttp.Cookie
	var response *stdhttp.Response
	for {
		request, err := stdhttp.NewRequestWithContext(ctx, stdhttp.MethodGet, current.String(), nil)
		if err != nil {
			return Document{}, fmt.Errorf("http fetch: create request: %w", err)
		}
		request.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,text/plain;q=0.8,*/*;q=0.7")
		request.Header.Set("Accept-Language", "en-GB,en;q=0.9")
		request.Header.Set("Cache-Control", "no-cache")
		request.Header.Set("Pragma", "no-cache")
		request.Header.Set("Upgrade-Insecure-Requests", "1")
		request.Header.Set("User-Agent", effectiveUserAgent)
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		response, err = client.Do(request)
		if err != nil {
			return Document{}, fmt.Errorf("http fetch: request: %w", err)
		}
		if setCookies := response.Cookies(); len(setCookies) > 0 {
			cookies = append(cookies, setCookies...)
		}
		next, ok := stdRedirectTarget(current, response)
		if !ok {
			break
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes))
		_ = response.Body.Close()
		if len(chain) >= maxRedirects {
			return Document{}, fmt.Errorf("http fetch: request: Get %q: stopped after %d redirects", next.String(), maxRedirects)
		}
		chain = append(chain, next.String())
		current = next
	}
	body, err := readBody(response.Body, response.Header.Get("Content-Type"))
	if err != nil {
		return Document{}, err
	}
	finalURL := current.String()
	parsedFinalURL, err := url.Parse(finalURL)
	if err != nil {
		return Document{}, fmt.Errorf("http fetch: parse final URL: %w", err)
	}
	headers := make(map[string]string, len(response.Header))
	for name, values := range response.Header {
		if len(values) > 0 {
			headers[strings.ToLower(name)] = strings.Join(values, ", ")
		}
	}
	portable := make([]Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		domain := cookie.Domain
		if domain == "" {
			domain = parsedFinalURL.Hostname()
		}
		path := cookie.Path
		if path == "" {
			path = "/"
		}
		portable = append(portable, Cookie{
			Name:     cookie.Name,
			Value:    cookie.Value,
			Domain:   domain,
			Path:     path,
			HTTPOnly: cookie.HttpOnly,
			Secure:   cookie.Secure,
		})
	}
	document := responseDocument(ProviderTLS, response.StatusCode, parsedFinalURL, response.Header.Get("Content-Type"), headers, body)
	document.Session = Session{
		UserAgent: effectiveUserAgent,
		Cookies:   portable,
	}
	document.RedirectChain = chain
	return document, nil
}

func stdRedirectTarget(current *url.URL, response *stdhttp.Response) (*url.URL, bool) {
	switch response.StatusCode {
	case stdhttp.StatusMovedPermanently, stdhttp.StatusFound, stdhttp.StatusSeeOther, stdhttp.StatusTemporaryRedirect, stdhttp.StatusPermanentRedirect:
	default:
		return nil, false
	}
	raw := response.Header.Get("Location")
	if raw == "" {
		return nil, false
	}
	location, err := current.Parse(raw)
	if err != nil {
		return nil, false
	}
	if scheme := strings.ToLower(location.Scheme); scheme != "http" && scheme != "https" {
		return nil, false
	}
	return location, true
}

func schemeChange(response *http.Response) (*url.URL, bool) {
	switch response.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return nil, false
	}
	if response.Request == nil || response.Request.URL == nil {
		return nil, false
	}
	location, err := response.Request.URL.Parse(response.Header.Get("location"))
	if err != nil || response.Header.Get("location") == "" || strings.EqualFold(location.Scheme, response.Request.URL.Scheme) {
		return nil, false
	}
	if scheme := strings.ToLower(location.Scheme); scheme != "http" && scheme != "https" {
		return nil, false
	}
	return location, true
}

func readBody(reader io.ReadCloser, contentType string) ([]byte, error) {
	limit := maxResponseBytes
	if mediaType, _, _ := mime.ParseMediaType(contentType); mediaType == "application/pdf" {
		limit = maxPDFBytes
	}
	body, readErr := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	closeErr := reader.Close()
	if readErr != nil {
		return nil, fmt.Errorf("http fetch: read response: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("http fetch: close response: %w", closeErr)
	}
	if len(body) > limit {
		return nil, fmt.Errorf("http fetch: response exceeds %d bytes", limit)
	}
	return body, nil
}

func responseDocument(provider Provider, status int, finalURL *url.URL, contentTypeHeader string, headers map[string]string, body []byte) Document {
	contentType := detectContentType(contentTypeHeader, finalURL.Path)
	if gzipResource(contentTypeHeader, finalURL.Path) {
		if unzipped, ok := gunzip(body); ok {
			body = unzipped
			contentType = ContentText
		}
	}
	document := Document{
		Provider:   provider,
		StatusCode: status,
		FinalURL:   finalURL.String(),
		Type:       contentType,
		Headers:    headers,
	}
	switch contentType {
	case ContentHTML:
		document.HTML = string(body)
	case ContentText:
		document.Text = strings.TrimSpace(string(body))
	case ContentPDF:
		document.Body = body
	}
	return document
}

func certificateRejected(err error) bool {
	var unknownAuthority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	return errors.As(err, &unknownAuthority) || errors.As(err, &hostname) || errors.As(err, &invalid)
}

func gzipResource(header string, path string) bool {
	mediaType, _, _ := mime.ParseMediaType(header)
	return mediaType == "application/gzip" || mediaType == "application/x-gzip" || strings.HasSuffix(strings.ToLower(path), ".gz")
}

func gunzip(body []byte) ([]byte, bool) {
	if len(body) < 2 || body[0] != 0x1f || body[1] != 0x8b {
		return nil, false
	}
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, false
	}
	defer reader.Close()
	inflated, err := io.ReadAll(io.LimitReader(reader, maxResponseBytes+1))
	if err != nil || len(inflated) > maxResponseBytes || bytes.IndexByte(inflated[:min(len(inflated), 512)], 0) >= 0 {
		return nil, false
	}
	return inflated, true
}

func responseHeaders(header http.Header) map[string]string {
	headers := make(map[string]string, len(header))
	for name, values := range header {
		headers[strings.ToLower(name)] = strings.Join(values, ", ")
	}
	return headers
}

func (c *HTTPClient) Locations(ctx context.Context, targets []string, session Session) (map[string]string, error) {
	resolved := make(map[string]string, len(targets))
	if len(targets) == 0 {
		return resolved, nil
	}
	first, err := url.Parse(targets[0])
	if err != nil {
		return nil, fmt.Errorf("http location: parse target URL: %w", err)
	}
	clients := c.clients(first, session, func(string) tlsclient.HttpClientOption { return tlsclient.WithNotFollowRedirects() })
	defer clients.CloseIdleConnections()
	if _, err := clients.get(first.Scheme); err != nil {
		return nil, err
	}
	effectiveUserAgent := userAgent
	if session.UserAgent != "" {
		effectiveUserAgent = session.UserAgent
	}
	headers := requestHeaders(effectiveUserAgent, session)
	var mu sync.Mutex
	var workers sync.WaitGroup
	jobs := make(chan string)
	for range min(maxConcurrentLocations, len(targets)) {
		workers.Go(func() {
			for target := range jobs {
				if location, err := locate(ctx, clients, target, headers.Clone()); err == nil {
					mu.Lock()
					resolved[target] = location
					mu.Unlock()
				}
			}
		})
	}
	for _, target := range targets {
		jobs <- target
	}
	close(jobs)
	workers.Wait()
	return resolved, nil
}

func locate(ctx context.Context, clients *schemeClients, targetURL string, headers http.Header) (string, error) {
	target, err := url.Parse(targetURL)
	if err != nil {
		return "", fmt.Errorf("http location: parse target URL: %w", err)
	}
	client, err := clients.get(target.Scheme)
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", fmt.Errorf("http location: create request: %w", err)
	}
	request.Header = headers
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("http location: request: %w", err)
	}
	_, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes))
	closeErr := response.Body.Close()
	if readErr != nil {
		return "", fmt.Errorf("http location: read response: %w", readErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("http location: close response: %w", closeErr)
	}
	location, err := url.Parse(response.Header.Get("location"))
	if err != nil || location.String() == "" {
		return "", fmt.Errorf("http location: %s answered %d without a valid location", targetURL, response.StatusCode)
	}
	return target.ResolveReference(location).String(), nil
}

func (c *HTTPClient) Submit(ctx context.Context, form Form, session Session) (Document, error) {
	action, err := url.Parse(form.Action)
	if err != nil {
		return Document{}, fmt.Errorf("http submit: parse action: %w", err)
	}
	client, err := c.client(action, session, sessionJar(action, session), tlsclient.WithNotFollowRedirects())
	if err != nil {
		return Document{}, err
	}
	defer client.CloseIdleConnections()
	method := strings.ToUpper(form.Method)
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(form.Values.Encode())
	} else {
		method = http.MethodGet
		action.RawQuery = form.Values.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, action.String(), body)
	if err != nil {
		return Document{}, fmt.Errorf("http submit: create request: %w", err)
	}
	effectiveUserAgent := userAgent
	if session.UserAgent != "" {
		effectiveUserAgent = session.UserAgent
	}
	request.Header = requestHeaders(effectiveUserAgent, session)
	request.Header.Set("sec-fetch-site", "same-origin")
	request.Header.Set("referer", form.Referer)
	if body != nil {
		request.Header.Set("content-type", "application/x-www-form-urlencoded")
		request.Header.Set("origin", action.Scheme+"://"+action.Host)
	}
	response, err := client.Do(request)
	if err != nil {
		return Document{}, fmt.Errorf("http submit: request: %w", err)
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes)); err != nil {
		_ = response.Body.Close()
		return Document{}, fmt.Errorf("http submit: read response: %w", err)
	}
	if err := response.Body.Close(); err != nil {
		return Document{}, fmt.Errorf("http submit: close response: %w", err)
	}
	return Document{
		Provider:   ProviderTLS,
		StatusCode: response.StatusCode,
		FinalURL:   action.String(),
		Type:       ContentUnknown,
		Session: Session{
			UserAgent: effectiveUserAgent,
			Cookies:   portableCookies(client.GetCookies(action), action.Hostname()),
		},
	}, nil
}

type schemeClients struct {
	jar     tlsclient.CookieJar
	build   func(scheme string) (tlsclient.HttpClient, error)
	mu      sync.Mutex
	clients map[string]tlsclient.HttpClient
}

func (c *HTTPClient) clients(target *url.URL, session Session, option func(scheme string) tlsclient.HttpClientOption) *schemeClients {
	jar := sessionJar(target, session)
	return &schemeClients{
		jar: jar,
		build: func(scheme string) (tlsclient.HttpClient, error) {
			return c.client(target, session, jar, option(scheme))
		},
		clients: make(map[string]tlsclient.HttpClient, 2),
	}
}

func (s *schemeClients) get(scheme string) (tlsclient.HttpClient, error) {
	scheme = strings.ToLower(scheme)
	s.mu.Lock()
	defer s.mu.Unlock()
	if client, ok := s.clients[scheme]; ok {
		return client, nil
	}
	client, err := s.build(scheme)
	if err != nil {
		return nil, err
	}
	s.clients[scheme] = client
	return client, nil
}

func (s *schemeClients) CloseIdleConnections() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, client := range s.clients {
		client.CloseIdleConnections()
	}
}

func sessionJar(target *url.URL, session Session) tlsclient.CookieJar {
	jar := tlsclient.NewCookieJar()
	if len(session.Cookies) > 0 {
		jar.SetCookies(target, requestCookies(session.Cookies))
	}
	return jar
}

func (c *HTTPClient) client(target *url.URL, session Session, jar tlsclient.CookieJar, extra ...tlsclient.HttpClientOption) (tlsclient.HttpClient, error) {
	profile := profiles.Chrome_150
	if session.Replayable() {
		profile = profiles.Chrome_152
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = DefaultHTTPTimeout
	}
	options := append([]tlsclient.HttpClientOption{
		tlsclient.WithTimeoutMilliseconds(int(timeout.Milliseconds())),
		tlsclient.WithClientProfile(profile),
		tlsclient.WithCookieJar(jar),
	}, extra...)
	proxyURL := c.proxyURL
	if c.current != nil {
		proxyURL = c.current(target.Hostname())
	}
	if session.ProxyURL != "" {
		proxyURL = session.ProxyURL
	}
	if proxyURL != "" {
		options = append(options, tlsclient.WithProxyUrl(proxyURL))
	}
	client, err := tlsclient.NewHttpClient(tlsclient.NewNoopLogger(), options...)
	if err != nil {
		return nil, fmt.Errorf("http fetch: create TLS client: %w", err)
	}
	return client, nil
}

func requestHeaders(userAgent string, session Session) http.Header {
	browser := func(name, fallback string) []string {
		if value := session.Headers[name]; value != "" {
			return []string{value}
		}
		return []string{fallback}
	}
	brands, platform := "", ""
	if session.UserAgent == "" {
		brands, platform = clientHintBrands, `"macOS"`
	}
	return http.Header{
		"sec-ch-ua":                 browser("sec-ch-ua", brands),
		"sec-ch-ua-mobile":          browser("sec-ch-ua-mobile", "?0"),
		"sec-ch-ua-platform":        browser("sec-ch-ua-platform", platform),
		"upgrade-insecure-requests": {"1"},
		"user-agent":                {userAgent},
		"accept":                    browser("accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8"),
		"sec-fetch-site":            {"none"},
		"sec-fetch-mode":            {"navigate"},
		"sec-fetch-user":            {"?1"},
		"sec-fetch-dest":            {"document"},
		"accept-language":           browser("accept-language", "en-US,en;q=0.9"),
		"priority":                  {"u=0, i"},
		http.HeaderOrderKey: {
			"sec-ch-ua", "sec-ch-ua-mobile", "sec-ch-ua-platform", "upgrade-insecure-requests", "user-agent", "accept",
			"sec-fetch-site", "sec-fetch-mode", "sec-fetch-user", "sec-fetch-dest", "accept-encoding", "accept-language", "priority",
		},
	}
}

func requestCookies(cookies []Cookie) []*http.Cookie {
	result := make([]*http.Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		current := &http.Cookie{
			Name:     cookie.Name,
			Value:    cookie.Value,
			Domain:   cookie.Domain,
			Path:     cookie.Path,
			HttpOnly: cookie.HTTPOnly,
			Secure:   cookie.Secure,
		}
		if cookie.Expires > 0 {
			current.Expires = time.Unix(int64(cookie.Expires), 0)
		}
		result = append(result, current)
	}
	return result
}

func detectContentType(header string, path string) ContentType {
	mediaType, _, _ := mime.ParseMediaType(header)
	switch {
	case mediaType == "text/html" || mediaType == "application/xhtml+xml" || mediaType == "":
		if strings.HasSuffix(strings.ToLower(path), ".pdf") {
			return ContentPDF
		}
		return ContentHTML
	case mediaType == "application/pdf":
		return ContentPDF
	case strings.HasPrefix(mediaType, "text/") || mediaType == "application/json" || mediaType == "application/xml" || strings.HasSuffix(mediaType, "+xml") || mediaType == "application/javascript" || mediaType == "application/x-javascript" || mediaType == "application/ecmascript":
		return ContentText
	default:
		return ContentUnknown
	}
}

func portableCookies(cookies []*http.Cookie, defaultDomain string) []Cookie {
	result := make([]Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		domain := cookie.Domain
		if domain == "" {
			domain = defaultDomain
		}
		path := cookie.Path
		if path == "" {
			path = "/"
		}
		expires := float64(0)
		if !cookie.Expires.IsZero() {
			expires = float64(cookie.Expires.Unix())
		}
		result = append(result, Cookie{
			Name:     cookie.Name,
			Value:    cookie.Value,
			Domain:   domain,
			Path:     path,
			Expires:  expires,
			HTTPOnly: cookie.HttpOnly,
			Secure:   cookie.Secure,
			SameSite: sameSite(cookie.SameSite),
		})
	}
	return result
}

func sameSite(value http.SameSite) string {
	switch value {
	case http.SameSiteLaxMode:
		return "Lax"
	case http.SameSiteStrictMode:
		return "Strict"
	case http.SameSiteNoneMode:
		return "None"
	default:
		return ""
	}
}
