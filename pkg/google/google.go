package google

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

const (
	clearanceCookie = "__Secure-ENID"
	replayAttempts  = 3
)

var (
	ErrQuery   = errors.New("google: query is required")
	ErrBlocked = errors.New("google: search blocked")
)

type Loader interface {
	fetch.Fetcher
	Locations(ctx context.Context, targets []string, session fetch.Session) (map[string]string, error)
}

type Request struct {
	Query      string `json:"query"`
	AIOverview bool   `json:"aiOverview,omitempty"`
}

type Search struct {
	Query      string         `json:"query"`
	Results    []Result       `json:"results"`
	AIOverview *Overview      `json:"aiOverview,omitempty"`
	Provider   fetch.Provider `json:"provider"`
}

type Service struct {
	pool    *Pool
	browser fetch.Fetcher
	http    Loader
	limiter *fetch.Limiter
}

func New(pool *Pool, browser fetch.Fetcher, http Loader, limiter *fetch.Limiter) *Service {
	return &Service{pool: pool, browser: browser, http: http, limiter: limiter}
}

func (s *Service) Search(ctx context.Context, request Request) (Search, error) {
	request.Query = strings.TrimSpace(request.Query)
	if request.Query == "" {
		return Search{}, ErrQuery
	}
	var result Search
	err := s.limiter.Run(ctx, func() error {
		var err error
		result, err = s.search(ctx, request)
		return err
	})
	return result, err
}

func (s *Service) search(ctx context.Context, request Request) (Search, error) {
	found, provider, session, err := s.load(ctx, SearchURL(request.Query, request.AIOverview))
	if err != nil {
		return Search{}, err
	}
	result := Search{Query: request.Query, Results: organicResults(found), Provider: provider}
	if result.Results == nil {
		result.Results = []Result{}
	}
	if request.AIOverview {
		overview, err := readOverview(found)
		if err != nil {
			return Search{}, err
		}
		result.AIOverview = &overview
	}
	s.resolveLinks(ctx, &result, session)
	return result, nil
}

func (s *Service) load(ctx context.Context, target string) (page, fetch.Provider, fetch.Session, error) {
	for range replayAttempts {
		taken, ok := s.pool.take()
		if !ok {
			break
		}
		document, err := s.http.Fetch(ctx, target, taken.session)
		if err != nil {
			s.pool.finish(taken, false)
			if ctx.Err() != nil {
				return page{}, "", fetch.Session{}, err
			}
			continue
		}
		found, err := readPage(document)
		if err != nil {
			s.pool.finish(taken, false)
			return page{}, "", fetch.Session{}, err
		}
		ownIP := taken.session.ProxyURL != ""
		s.pool.finish(taken, !found.results && (!found.sorry || ownIP))
		if found.sorry && !ownIP {
			return page{}, "", fetch.Session{}, fmt.Errorf("%w: Google answered /sorry for this machine's exit IP", ErrBlocked)
		}
		if found.results {
			return found, fetch.ProviderReplay, taken.session, nil
		}
	}

	found, session, _, err := s.mint(ctx, target)
	if err != nil {
		return page{}, "", fetch.Session{}, err
	}
	return found, fetch.ProviderPatchright, session, nil
}

func (s *Service) Mint(ctx context.Context, query string) error {
	_, _, minted, err := s.mint(ctx, SearchURL(query, false))
	if err == nil && !minted {
		return fmt.Errorf("%w: browser search set no %s cookie", ErrBlocked, clearanceCookie)
	}
	return err
}

func (s *Service) PoolSize() int {
	return s.pool.Size()
}

func (s *Service) mint(ctx context.Context, target string) (page, fetch.Session, bool, error) {
	document, err := s.browser.Fetch(ctx, target, fetch.Session{})
	if err != nil {
		return page{}, fetch.Session{}, false, err
	}
	found, err := readPage(document)
	if err != nil {
		return page{}, fetch.Session{}, false, err
	}
	if !found.results {
		return page{}, fetch.Session{}, false, fmt.Errorf("%w: browser search returned %d at %s", ErrBlocked, document.StatusCode, document.FinalURL)
	}
	minted := slices.ContainsFunc(document.Session.Cookies, func(cookie fetch.Cookie) bool { return cookie.Name == clearanceCookie })
	if minted {
		s.pool.add(document.Session)
	}
	return found, document.Session, minted, nil
}
