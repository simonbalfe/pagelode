package google

import (
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

type Cookie struct {
	ID       int64
	Session  fetch.Session
	Searches int
	MintedAt time.Time
}

type Store interface {
	LoadGoogleCookies(limit int) ([]Cookie, error)
	SaveGoogleCookie(Cookie) (int64, error)
	UpdateGoogleCookie(id int64, searches int, used time.Time, blocked bool) error
}

type Pool struct {
	mu      sync.Mutex
	limit   int
	proxied bool
	cookies []*Cookie
	store   Store
	now     func() time.Time
}

type lease struct {
	cookie   *Cookie
	session  fetch.Session
	searches int
}

func NewPool(limit int, proxied bool) *Pool {
	return &Pool{limit: limit, proxied: proxied, now: time.Now}
}

func (p *Pool) Restore(store Store) error {
	stored, err := store.LoadGoogleCookies(p.limit)
	if err != nil {
		return fmt.Errorf("restore google cookies: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, cookie := range stored {
		if (cookie.Session.ProxyURL != "") == p.proxied {
			p.cookies = append(p.cookies, &cookie)
		}
	}
	p.store = store
	return nil
}

func (p *Pool) Size() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.cookies)
}

func (p *Pool) take() (lease, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.cookies) == 0 {
		return lease{}, false
	}
	chosen := slices.MinFunc(p.cookies, func(a, b *Cookie) int { return a.Searches - b.Searches })
	chosen.Searches++
	if chosen.Searches >= p.limit {
		p.remove(chosen)
	}
	return lease{cookie: chosen, session: chosen.Session, searches: chosen.Searches}, true
}

func (p *Pool) finish(taken lease, blocked bool) {
	p.mu.Lock()
	if blocked {
		p.remove(taken.cookie)
	}
	store := p.store
	id := taken.cookie.ID
	p.mu.Unlock()
	if store == nil {
		return
	}
	if err := store.UpdateGoogleCookie(id, taken.searches, p.now(), blocked); err != nil {
		slog.Warn("google cookie use not persisted", "id", id, "error", err)
	}
}

func (p *Pool) add(session fetch.Session) {
	cookie := &Cookie{Session: session, Searches: 1, MintedAt: p.now()}
	p.mu.Lock()
	store := p.store
	p.mu.Unlock()
	if store != nil {
		id, err := store.SaveGoogleCookie(*cookie)
		if err != nil {
			slog.Warn("google cookie not persisted", "error", err)
		}
		cookie.ID = id
	}
	if cookie.Searches >= p.limit {
		return
	}
	p.mu.Lock()
	p.cookies = append(p.cookies, cookie)
	p.mu.Unlock()
}

func (p *Pool) remove(cookie *Cookie) {
	p.cookies = slices.DeleteFunc(p.cookies, func(current *Cookie) bool { return current == cookie })
}
