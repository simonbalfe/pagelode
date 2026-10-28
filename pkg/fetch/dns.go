package fetch

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	ProviderDNS          Provider = "dns"
	dnsCacheSweepEntries          = 100_000
)

var ErrHostNotFound = errors.New("dns: host not found")

type DNSRecord struct {
	Addresses   []string `json:"addresses,omitempty"`
	NameServers []string `json:"nameServers,omitempty"`
}

type ResolverOptions struct {
	Server      string
	Concurrency int
	Timeout     time.Duration
	CacheTTL    time.Duration
}

type Resolver struct {
	resolver *net.Resolver
	slots    chan struct{}
	timeout  time.Duration
	ttl      time.Duration
	mu       sync.Mutex
	cache    map[string]dnsEntry
}

type dnsEntry struct {
	record  DNSRecord
	err     error
	expires time.Time
}

func NewResolver(options ResolverOptions) *Resolver {
	resolver := net.DefaultResolver
	if options.Server != "" {
		server := options.Server
		if _, _, err := net.SplitHostPort(server); err != nil {
			server = net.JoinHostPort(server, "53")
		}
		resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, network, server)
		}}
	}
	return &Resolver{
		resolver: resolver,
		slots:    make(chan struct{}, max(options.Concurrency, 1)),
		timeout:  options.Timeout,
		ttl:      options.CacheTTL,
		cache:    make(map[string]dnsEntry),
	}
}

func (r *Resolver) Check(ctx context.Context, host string) (DNSRecord, error) {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if net.ParseIP(host) != nil {
		return DNSRecord{Addresses: []string{host}}, nil
	}
	if entry, ok := r.cached(host); ok {
		return entry.record, entry.err
	}
	record, err := r.lookup(ctx, host)
	if err != nil && !errors.Is(err, ErrHostNotFound) && ctx.Err() == nil {
		record, err = r.lookup(ctx, host)
	}
	if err == nil || errors.Is(err, ErrHostNotFound) {
		r.store(host, dnsEntry{record: record, err: err, expires: time.Now().Add(r.ttl)})
	}
	return record, err
}

func (r *Resolver) lookup(ctx context.Context, host string) (DNSRecord, error) {
	select {
	case r.slots <- struct{}{}:
	case <-ctx.Done():
		return DNSRecord{}, ctx.Err()
	}
	defer func() { <-r.slots }()
	if r.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}

	addresses, err := r.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return DNSRecord{}, ErrHostNotFound
		}
		return DNSRecord{}, err
	}
	record := DNSRecord{Addresses: make([]string, 0, len(addresses))}
	for _, address := range addresses {
		record.Addresses = append(record.Addresses, address.IP.String())
	}
	record.NameServers = r.nameServers(ctx, host)
	return record, nil
}

func (r *Resolver) nameServers(ctx context.Context, host string) []string {
	for zone := host; strings.Contains(zone, "."); zone = zone[strings.IndexByte(zone, '.')+1:] {
		servers, err := r.resolver.LookupNS(ctx, zone)
		if err == nil && len(servers) > 0 {
			result := make([]string, 0, len(servers))
			for _, server := range servers {
				result = append(result, strings.TrimSuffix(strings.ToLower(server.Host), "."))
			}
			return result
		}
		if ctx.Err() != nil {
			return nil
		}
	}
	return nil
}

func (r *Resolver) cached(host string) (dnsEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.cache[host]
	if !ok || time.Now().After(entry.expires) {
		return dnsEntry{}, false
	}
	return entry, true
}

func (r *Resolver) store(host string, entry dnsEntry) {
	if r.ttl <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cache) >= dnsCacheSweepEntries {
		now := time.Now()
		for key, current := range r.cache {
			if now.After(current.expires) {
				delete(r.cache, key)
			}
		}
	}
	r.cache[host] = entry
}
