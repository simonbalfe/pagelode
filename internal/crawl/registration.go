package crawl

import (
	"context"
	"net"

	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

func (r *run) lookupRegistration(ctx context.Context) <-chan *model.Registration {
	result := make(chan *model.Registration, 1)
	domain := links.RegisteredDomain(r.host)
	if r.crawler.registry == nil || domain == "" || net.ParseIP(domain) != nil {
		result <- nil
		return result
	}
	go func() {
		registration, err := r.crawler.registry.Registered(ctx, domain)
		if err != nil {
			result <- nil
			return
		}
		result <- &model.Registration{Domain: domain, Date: registration.Date, Source: registration.Source, URL: registration.URL}
	}()
	return result
}

func (r *run) awaitRegistration(result <-chan *model.Registration) {
	r.site.Registration = <-result
}
