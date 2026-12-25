package crawl

import (
	"context"
	"math/rand/v2"
	"time"
)

type domainGate struct {
	token chan struct{}
	last  time.Time
	users int
}

type hostSlots struct {
	slots chan struct{}
	users int
}

type leases struct {
	gates map[string]*domainGate
	hosts map[string]*hostSlots
}

func (c *Crawler) gate(l *leases, domain string) *domainGate {
	if g, ok := l.gates[domain]; ok {
		return g
	}
	c.mu.Lock()
	g, ok := c.domains[domain]
	if !ok {
		g = &domainGate{token: make(chan struct{}, 1)}
		c.domains[domain] = g
	}
	g.users++
	c.mu.Unlock()
	l.gates[domain] = g
	return g
}

func (c *Crawler) hostSlots(l *leases, key string) *hostSlots {
	if h, ok := l.hosts[key]; ok {
		return h
	}
	c.mu.Lock()
	h, ok := c.hosts[key]
	if !ok {
		h = &hostSlots{slots: make(chan struct{}, c.options.HostLimit)}
		c.hosts[key] = h
	}
	h.users++
	c.mu.Unlock()
	l.hosts[key] = h
	return h
}

func (c *Crawler) release(l *leases) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for domain, g := range l.gates {
		g.users--
		if g.users == 0 {
			delete(c.domains, domain)
		}
	}
	for key, h := range l.hosts {
		h.users--
		if h.users == 0 {
			delete(c.hosts, key)
		}
	}
	l.gates, l.hosts = map[string]*domainGate{}, map[string]*hostSlots{}
}

func (c *Crawler) delay() time.Duration {
	low, high := c.options.DomainDelayMin, c.options.DomainDelayMax
	if high <= low {
		return low
	}
	return low + time.Duration(rand.Int64N(int64(high-low)+1))
}

func acquire(ctx context.Context, slots chan struct{}) error {
	select {
	case slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func sleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	select {
	case <-ctx.Done():
		timer.Stop()
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
