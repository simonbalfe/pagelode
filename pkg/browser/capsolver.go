package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

var dataDomeConfig = regexp.MustCompile(`var\s+dd\s*=\s*(\{[^}]*\})`)

type CapSolverFetcher interface {
	Fetch(context.Context, string, fetch.Session) (fetch.Document, error)
}

type CapSolver struct {
	api              *CapSolverAPI
	proxyURL         string
	proxy            string
	challengeFetcher CapSolverFetcher
	solvedFetcher    CapSolverFetcher
}

func NewCapSolver(api *CapSolverAPI, proxyURL string, challengeFetcher CapSolverFetcher, solvedFetcher CapSolverFetcher) (*CapSolver, error) {
	if api == nil || proxyURL == "" {
		return nil, nil
	}
	proxy, err := solverProxy(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("capsolver: configure proxy: %w", err)
	}
	return &CapSolver{
		api:              api,
		proxyURL:         proxyURL,
		proxy:            proxy,
		challengeFetcher: challengeFetcher,
		solvedFetcher:    solvedFetcher,
	}, nil
}

func (c *CapSolver) Solves(vendor string) bool {
	return vendor == fetch.VendorCloudflare || vendor == fetch.VendorDataDome
}

func ResolveProxy(ctx context.Context, raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("capsolver: parse proxy: %w", err)
	}
	host := parsed.Hostname()
	if host == "" || parsed.Port() == "" {
		return "", errors.New("capsolver: proxy must include host and port")
	}
	if net.ParseIP(host) != nil {
		return raw, nil
	}
	canonical, canonicalErr := net.DefaultResolver.LookupCNAME(ctx, host)
	canonical = strings.TrimSuffix(canonical, ".")
	if canonicalErr == nil && canonical != "" && !strings.EqualFold(canonical, host) {
		parsed.Host = net.JoinHostPort(canonical, parsed.Port())
		return parsed.String(), nil
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return "", fmt.Errorf("capsolver: resolve proxy host: %w", err)
	}
	for _, address := range addresses {
		if ipv4 := address.IP.To4(); ipv4 != nil {
			parsed.Host = net.JoinHostPort(ipv4.String(), parsed.Port())
			return parsed.String(), nil
		}
	}
	return "", errors.New("capsolver: proxy host has no IPv4 address")
}

func (c *CapSolver) Fetch(ctx context.Context, targetURL string, session fetch.Session) (fetch.Document, error) {
	bootstrap, err := c.challengeFetcher.Fetch(ctx, targetURL, session)
	if err != nil {
		return fetch.Document{}, fmt.Errorf("capsolver: fetch challenge page: %w", err)
	}
	debug("challenge_fetched", map[string]any{"status": bootstrap.StatusCode, "user_agent_major": chromeMajor(bootstrap.Session.UserAgent), "cookies": len(bootstrap.Session.Cookies)})
	verdict := fetch.Classify(bootstrap)
	if verdict.Kind != fetch.Blocked {
		debug("challenge_absent", map[string]any{"classification": string(verdict.Kind)})
		bootstrap.Provider = fetch.ProviderCapSolver
		return bootstrap, nil
	}
	var solved fetch.Session
	switch verdict.Vendor {
	case fetch.VendorDataDome:
		solved, err = c.solveDataDome(ctx, targetURL, bootstrap)
	case fetch.VendorCloudflare:
		solved, err = c.solveCloudflare(ctx, targetURL, bootstrap)
	default:
		err = fmt.Errorf("capsolver: no solver for this block (%s)", verdict.Reason)
	}
	if err != nil {
		return fetch.Document{}, err
	}
	document, err := c.solvedFetcher.Fetch(ctx, targetURL, solved)
	if err != nil {
		return fetch.Document{}, fmt.Errorf("capsolver: fetch solved page: %w", err)
	}
	document.Provider = fetch.ProviderCapSolver
	return document, nil
}

func (c *CapSolver) solveCloudflare(ctx context.Context, targetURL string, bootstrap fetch.Document) (fetch.Session, error) {
	if !strings.Contains(bootstrap.HTML, "/cdn-cgi/challenge-platform/") {
		return fetch.Session{}, errors.New("capsolver: Cloudflare blocked the request without a challenge to solve")
	}
	solved, err := c.api.solve(ctx, task{
		Type:       "AntiCloudflareTask",
		WebsiteURL: targetURL,
		Proxy:      c.proxy,
		UserAgent:  bootstrap.Session.UserAgent,
		HTML:       bootstrap.HTML,
	})
	if err != nil {
		return fetch.Session{}, err
	}
	if solved.UserAgent == "" || len(solved.Cookies) == 0 {
		return fetch.Session{}, errors.New("capsolver: solution omitted browser session")
	}
	debug("challenge_solved", map[string]any{"vendor": fetch.VendorCloudflare, "user_agent_major": chromeMajor(solved.UserAgent), "cookies": len(solved.Cookies)})
	session := bootstrap.Session
	session.UserAgent = solved.UserAgent
	return withCookies(session, targetURL, solved.Cookies)
}

func (c *CapSolver) solveDataDome(ctx context.Context, targetURL string, bootstrap fetch.Document) (fetch.Session, error) {
	pageURL := bootstrap.FinalURL
	if pageURL == "" {
		pageURL = targetURL
	}
	captchaURL, err := dataDomeCaptchaURL(bootstrap.HTML, pageURL)
	if err != nil {
		return fetch.Session{}, err
	}
	solved, err := c.api.DataDome(ctx, DataDomeTask{CaptchaURL: captchaURL, UserAgent: bootstrap.Session.UserAgent, ProxyURL: c.proxyURL})
	if err != nil {
		return fetch.Session{}, err
	}
	cookie, err := http.ParseSetCookie(solved)
	if err != nil {
		return fetch.Session{}, fmt.Errorf("capsolver: parse DataDome cookie: %w", err)
	}
	debug("challenge_solved", map[string]any{"vendor": fetch.VendorDataDome, "user_agent_major": chromeMajor(bootstrap.Session.UserAgent)})
	return withCookies(bootstrap.Session, targetURL, map[string]string{cookie.Name: cookie.Value})
}

func dataDomeCaptchaURL(html string, pageURL string) (string, error) {
	match := dataDomeConfig.FindStringSubmatch(html)
	if match == nil {
		return "", errors.New("capsolver: DataDome challenge has no dd configuration")
	}
	var config struct {
		Kind   string `json:"rt"`
		ID     string `json:"cid"`
		Hash   string `json:"hsh"`
		Type   string `json:"t"`
		S      int    `json:"s"`
		E      string `json:"e"`
		B      int    `json:"b"`
		Host   string `json:"host"`
		Cookie string `json:"cookie"`
	}
	if err := json.Unmarshal([]byte(strings.ReplaceAll(match[1], "'", `"`)), &config); err != nil {
		return "", fmt.Errorf("capsolver: parse DataDome configuration: %w", err)
	}
	if config.Type == "bv" {
		return "", errors.New("capsolver: DataDome has banned this IP (t=bv)")
	}
	host := config.Host
	if host == "" {
		host = "geo.captcha-delivery.com"
	}
	query := url.Values{}
	query.Set("initialCid", config.ID)
	query.Set("hash", config.Hash)
	query.Set("cid", config.Cookie)
	query.Set("referer", pageURL)
	query.Set("s", fmt.Sprint(config.S))
	if config.Kind == "i" {
		query.Set("b", fmt.Sprint(config.B))
		query.Set("dm", "cd")
		return "https://" + host + "/interstitial/?" + query.Encode(), nil
	}
	query.Set("t", config.Type)
	query.Set("e", config.E)
	return "https://" + host + "/captcha/?" + query.Encode(), nil
}

func withCookies(session fetch.Session, targetURL string, cookies map[string]string) (fetch.Session, error) {
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return fetch.Session{}, fmt.Errorf("capsolver: parse target URL: %w", err)
	}
	merged := append([]fetch.Cookie(nil), session.Cookies...)
	indexes := make(map[string]int, len(merged))
	for index, cookie := range merged {
		indexes[cookie.Name] = index
	}
	for name, value := range cookies {
		cookie := fetch.Cookie{Name: name, Value: value, Domain: parsed.Hostname(), Path: "/"}
		if index, ok := indexes[name]; ok {
			merged[index] = cookie
		} else {
			merged = append(merged, cookie)
		}
	}
	session.Cookies = merged
	return session, nil
}

func chromeMajor(userAgent string) string {
	const marker = "Chrome/"
	start := strings.Index(userAgent, marker)
	if start < 0 {
		return ""
	}
	version := userAgent[start+len(marker):]
	if end := strings.IndexByte(version, '.'); end >= 0 {
		return version[:end]
	}
	return version
}

func solverProxy(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if parsed.User == nil {
		return "", errors.New("proxy must include username and password")
	}
	password, ok := parsed.User.Password()
	if !ok || parsed.User.Username() == "" || password == "" {
		return "", errors.New("proxy must include username and password")
	}
	return taskProxy(raw)
}
