package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	stdhttp "net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	http "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

const clearanceCookie = "__Secure-ENID"

type cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	HTTPOnly bool    `json:"http_only"`
	Secure   bool    `json:"secure"`
}

type render struct {
	StatusCode int      `json:"status_code"`
	FinalURL   string   `json:"final_url"`
	Title      string   `json:"title"`
	HTML       string   `json:"html"`
	UserAgent  string   `json:"user_agent"`
	Cookies    []cookie `json:"cookies"`
	Replay     struct {
		Headers map[string]string `json:"headers"`
	} `json:"replay"`
}

type page struct {
	status   int
	title    string
	searched bool
	overview string
}

type service struct {
	url   string
	token string
}

func newService() service {
	address := os.Getenv("PAGELODE_BROWSER_URL")
	if address == "" {
		address = "http://127.0.0.1:8090"
	}
	return service{url: address, token: os.Getenv("PAGELODE_BROWSER_TOKEN")}
}

func (s service) harvest(identity, query string) (render, error) {
	payload, err := json.Marshal(map[string]any{
		"url":        searchURL(query),
		"identity":   identity,
		"wait_until": "load",
		"settle_ms":  3000,
	})
	if err != nil {
		return render{}, err
	}
	data, status, err := s.call(stdhttp.MethodPost, "/v1/render", payload, 90*time.Second)
	if err != nil {
		return render{}, fmt.Errorf("render: %w", err)
	}
	if status != stdhttp.StatusOK {
		return render{}, fmt.Errorf("render: %d %s", status, data)
	}
	var result render
	if err := json.Unmarshal(data, &result); err != nil {
		return render{}, fmt.Errorf("render: %w", err)
	}
	return result, nil
}

func (s service) forget(identity string) {
	_, _, _ = s.call(stdhttp.MethodDelete, "/v1/identities/"+identity, nil, 30*time.Second)
}

func (s service) call(method, path string, body []byte, timeout time.Duration) ([]byte, int, error) {
	request, err := stdhttp.NewRequest(method, s.url+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("content-type", "application/json")
	if s.token != "" {
		request.Header.Set("authorization", "Bearer "+s.token)
	}
	response, err := (&stdhttp.Client{Timeout: timeout}).Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	return data, response.StatusCode, err
}

func replay(query string, headers map[string]string, cookies []cookie) (page, error) {
	target := searchURL(query)
	client, err := tlsclient.NewHttpClient(tlsclient.NewNoopLogger(),
		tlsclient.WithTimeoutSeconds(30),
		tlsclient.WithClientProfile(profiles.Chrome_152),
		tlsclient.WithCookieJar(tlsclient.NewCookieJar()),
		tlsclient.WithNotFollowRedirects(),
	)
	if err != nil {
		return page{}, err
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return page{}, err
	}
	jar := make([]*http.Cookie, 0, len(cookies))
	for _, item := range cookies {
		jar = append(jar, &http.Cookie{Name: item.Name, Value: item.Value, Domain: item.Domain, Path: item.Path})
	}
	client.SetCookies(parsed, jar)
	request, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return page{}, err
	}
	header := http.Header{
		"upgrade-insecure-requests": {"1"},
		"sec-fetch-site":            {"none"},
		"sec-fetch-mode":            {"navigate"},
		"sec-fetch-user":            {"?1"},
		"sec-fetch-dest":            {"document"},
		"priority":                  {"u=0, i"},
		http.HeaderOrderKey: {
			"sec-ch-ua", "sec-ch-ua-mobile", "sec-ch-ua-platform", "upgrade-insecure-requests", "user-agent", "accept",
			"sec-fetch-site", "sec-fetch-mode", "sec-fetch-user", "sec-fetch-dest", "accept-encoding", "accept-language", "priority",
		},
	}
	for name, value := range headers {
		header[strings.ToLower(name)] = []string{value}
	}
	request.Header = header
	response, err := client.Do(request)
	if err != nil {
		return page{}, fmt.Errorf("replay: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return page{}, err
	}
	return parse(response.StatusCode, string(data))
}

func parse(status int, html string) (page, error) {
	document, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return page{}, err
	}
	document.Find("script, style, noscript").Remove()
	title := strings.TrimSpace(document.Find("title").First().Text())
	result := page{status: status, title: title, searched: status == stdhttp.StatusOK && strings.HasSuffix(title, " - Google Search")}
	heading := document.Find(`[role="heading"]`).FilterFunction(func(_ int, selection *goquery.Selection) bool {
		return strings.TrimSpace(selection.Text()) == "AI Overview"
	}).First()
	if heading.Length() == 0 {
		return result, nil
	}
	block := heading.Closest(`[data-scope-id="turn"]`)
	if block.Length() == 0 {
		return result, fmt.Errorf(`AI Overview heading has no [data-scope-id="turn"] container`)
	}
	var words []string
	collect(block, &words)
	result.overview = strings.Join(words, " ")
	return result, nil
}

func collect(selection *goquery.Selection, words *[]string) {
	selection.Contents().Each(func(_ int, child *goquery.Selection) {
		if goquery.NodeName(child) == "#text" {
			*words = append(*words, strings.Fields(child.Text())...)
			return
		}
		collect(child, words)
	})
}

func searchURL(query string) string {
	return "https://www.google.com/search?hl=en&q=" + url.QueryEscape(query)
}

func randomHex() string {
	buffer := make([]byte, 4)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}
