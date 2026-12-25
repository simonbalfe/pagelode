package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	rdapBootstrapURL = "https://data.iana.org/rdap/dns.json"
	waybackCDXURL    = "https://web.archive.org/cdx/search/cdx"
	maxRegistryBody  = 1 << 20
	registryAgent    = "pagelode-quickenrich/1.0"
)

var ErrNoRegistration = errors.New("no registration date")

type RegistryOptions struct {
	Concurrency int
	Timeout     time.Duration
}

type Registration struct {
	Date   time.Time
	Source string
	URL    string
}

type Registry struct {
	client  *http.Client
	slots   chan struct{}
	mu      sync.Mutex
	servers map[string]string
}

func NewRegistry(options RegistryOptions) *Registry {
	if options.Concurrency <= 0 {
		return nil
	}
	return &Registry{
		client: &http.Client{Timeout: options.Timeout},
		slots:  make(chan struct{}, options.Concurrency),
	}
}

func (r *Registry) Registered(ctx context.Context, domain string) (Registration, error) {
	domain = strings.TrimSuffix(strings.ToLower(domain), ".")
	registration, rdapErr := r.rdap(ctx, domain)
	if rdapErr == nil {
		return registration, nil
	}
	registration, waybackErr := r.wayback(ctx, domain)
	if waybackErr == nil {
		return registration, nil
	}
	return Registration{}, errors.Join(rdapErr, waybackErr)
}

func (r *Registry) rdap(ctx context.Context, domain string) (Registration, error) {
	server, err := r.rdapServer(ctx, domain)
	if err != nil {
		return Registration{}, err
	}
	address := server + "domain/" + url.PathEscape(domain)
	var answer struct {
		Events []struct {
			Action string `json:"eventAction"`
			Date   string `json:"eventDate"`
		} `json:"events"`
	}
	if err := r.getJSON(ctx, address, "application/rdap+json", &answer); err != nil {
		return Registration{}, err
	}
	for _, event := range answer.Events {
		if strings.EqualFold(event.Action, "registration") {
			date, err := time.Parse(time.RFC3339, event.Date)
			if err != nil {
				return Registration{}, fmt.Errorf("rdap %s: %w", domain, err)
			}
			return Registration{Date: date.UTC(), Source: "rdap", URL: address}, nil
		}
	}
	return Registration{}, fmt.Errorf("rdap %s: %w", domain, ErrNoRegistration)
}

func (r *Registry) rdapServer(ctx context.Context, domain string) (string, error) {
	servers, err := r.rdapServers(ctx)
	if err != nil {
		return "", err
	}
	labels := strings.Split(domain, ".")
	for index := range labels {
		if server, ok := servers[strings.Join(labels[index:], ".")]; ok {
			return server, nil
		}
	}
	return "", fmt.Errorf("rdap %s: no server for tld", domain)
}

func (r *Registry) rdapServers(ctx context.Context) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.servers != nil {
		return r.servers, nil
	}
	servers, err := r.loadBootstrap(ctx)
	if err != nil {
		return nil, err
	}
	r.servers = servers
	return servers, nil
}

func (r *Registry) loadBootstrap(ctx context.Context) (map[string]string, error) {
	var file struct {
		Services [][][]string `json:"services"`
	}
	if err := r.getJSON(ctx, rdapBootstrapURL, "application/json", &file); err != nil {
		return nil, fmt.Errorf("rdap bootstrap: %w", err)
	}
	servers := map[string]string{}
	for _, service := range file.Services {
		if len(service) < 2 || len(service[1]) == 0 {
			continue
		}
		base := service[1][0]
		if !strings.HasSuffix(base, "/") {
			base += "/"
		}
		for _, tld := range service[0] {
			servers[strings.ToLower(tld)] = base
		}
	}
	return servers, nil
}

func (r *Registry) wayback(ctx context.Context, domain string) (Registration, error) {
	query := url.Values{"url": {domain}, "limit": {"1"}, "fl": {"timestamp"}, "output": {"json"}}
	address := waybackCDXURL + "?" + query.Encode()
	var rows [][]string
	if err := r.getJSON(ctx, address, "application/json", &rows); err != nil {
		return Registration{}, err
	}
	if len(rows) < 2 || len(rows[1]) == 0 {
		return Registration{}, fmt.Errorf("wayback %s: %w", domain, ErrNoRegistration)
	}
	date, err := time.Parse("20060102150405", rows[1][0])
	if err != nil {
		return Registration{}, fmt.Errorf("wayback %s: %w", domain, err)
	}
	return Registration{Date: date.UTC(), Source: "wayback", URL: "https://web.archive.org/web/" + rows[1][0] + "/" + domain}, nil
}

func (r *Registry) getJSON(ctx context.Context, address string, accept string, target any) error {
	select {
	case r.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-r.slots }()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", accept)
	request.Header.Set("User-Agent", registryAgent)
	response, err := r.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("get %s: status %d", address, response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxRegistryBody)).Decode(target)
}
