package fetch

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
)

type MailRecords struct {
	MX    []string
	TXT   []string
	DMARC []string
}

func (r *Resolver) Mail(ctx context.Context, domain string) (MailRecords, error) {
	domain = strings.TrimSuffix(strings.ToLower(domain), ".")
	queries := []func(context.Context) ([]string, error){
		func(ctx context.Context) ([]string, error) { return r.mxHosts(ctx, domain) },
		func(ctx context.Context) ([]string, error) { return r.resolver.LookupTXT(ctx, domain) },
		func(ctx context.Context) ([]string, error) { return r.resolver.LookupTXT(ctx, "_dmarc."+domain) },
	}
	results := make([][]string, len(queries))
	errs := make([]error, len(queries))
	var group sync.WaitGroup
	for index, query := range queries {
		group.Go(func() { results[index], errs[index] = r.records(ctx, query) })
	}
	group.Wait()
	if err := errors.Join(errs...); err != nil {
		return MailRecords{}, err
	}
	return MailRecords{MX: results[0], TXT: results[1], DMARC: results[2]}, nil
}

func (r *Resolver) mxHosts(ctx context.Context, domain string) ([]string, error) {
	records, err := r.resolver.LookupMX(ctx, domain)
	hosts := make([]string, 0, len(records))
	for _, record := range records {
		if host := strings.TrimSuffix(strings.ToLower(record.Host), "."); host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts, err
}

func (r *Resolver) records(ctx context.Context, query func(context.Context) ([]string, error)) ([]string, error) {
	values, err := r.query(ctx, query)
	if err != nil && !errors.Is(err, ErrHostNotFound) && ctx.Err() == nil {
		values, err = r.query(ctx, query)
	}
	if errors.Is(err, ErrHostNotFound) {
		return nil, nil
	}
	return values, err
}

func (r *Resolver) query(ctx context.Context, query func(context.Context) ([]string, error)) ([]string, error) {
	select {
	case r.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-r.slots }()
	if r.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}
	values, err := query(ctx)
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return nil, ErrHostNotFound
	}
	return values, err
}
