package fetch

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	plainUserAgent = "Mozilla/5.0 (compatible; PageLode/1.0)"
	plainTimeout   = 60 * time.Second
)

type PlainClient struct {
	client *http.Client
}

func NewPlainClient(proxyFor func(host string) string) *PlainClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ForceAttemptHTTP2 = false
	transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	transport.Proxy = func(request *http.Request) (*url.URL, error) {
		if proxyFor == nil {
			return nil, nil
		}
		proxy := proxyFor(request.URL.Hostname())
		if proxy == "" {
			return nil, nil
		}
		return url.Parse(proxy)
	}
	return &PlainClient{client: &http.Client{Transport: transport, Timeout: plainTimeout}}
}

func (c *PlainClient) Fetch(ctx context.Context, targetURL string, _ Session) (Document, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return Document{}, fmt.Errorf("plain fetch: create request: %w", err)
	}
	request.Header.Set("user-agent", plainUserAgent)
	request.Header.Set("accept", "*/*")
	response, err := c.client.Do(request)
	if err != nil {
		return Document{}, fmt.Errorf("plain fetch: request: %w", err)
	}
	body, err := readBody(response.Body, response.Header.Get("content-type"))
	if err != nil {
		return Document{}, err
	}
	headers := make(map[string]string, len(response.Header))
	for name, values := range response.Header {
		headers[strings.ToLower(name)] = strings.Join(values, ", ")
	}
	document := responseDocument(ProviderPlain, response.StatusCode, response.Request.URL, response.Header.Get("content-type"), headers, body)
	document.RedirectChain = redirectChain(response.Request)
	return document, nil
}

func redirectChain(request *http.Request) []string {
	chain := []string{request.URL.String()}
	for request.Response != nil && request.Response.Request != nil {
		request = request.Response.Request
		chain = append([]string{request.URL.String()}, chain...)
	}
	return chain
}
