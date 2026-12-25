package sitemap

import (
	"errors"
	"net/url"
	"strings"
)

const (
	defaultLimit      = 500
	maximumLimit      = 5000
	maximumPatterns   = 20
	maximumPatternLen = 200
)

type Request struct {
	URL           string   `json:"url"`
	Limit         int      `json:"limit,omitempty"`
	MaxDurationMS int      `json:"maxDurationMs,omitempty"`
	Subdomains    bool     `json:"subdomains,omitempty"`
	Include       []string `json:"include,omitempty"`
	Exclude       []string `json:"exclude,omitempty"`
	Depth         int      `json:"depth,omitempty"`
	Render        string   `json:"render,omitempty"`
	Explore       bool     `json:"explore,omitempty"`
	Types         bool     `json:"types,omitempty"`
	BlockAssets   bool     `json:"blockAssets,omitempty"`
}

func (r Request) Validate() (Request, error) {
	if !strings.Contains(r.URL, "://") {
		r.URL = "https://" + r.URL
	}
	target, err := url.ParseRequestURI(r.URL)
	if err != nil || target.Hostname() == "" || target.User != nil || target.Scheme != "http" && target.Scheme != "https" {
		return Request{}, errors.New("map URL must be HTTP(S) without credentials")
	}
	if target.Path == "" {
		target.Path = "/"
	}
	target.Fragment = ""
	r.URL = target.String()
	if r.Limit == 0 {
		r.Limit = defaultLimit
	}
	if r.Limit < 1 || r.Limit > maximumLimit {
		return Request{}, errors.New("limit must be between 1 and 5000")
	}
	if r.MaxDurationMS == 0 {
		r.MaxDurationMS = 30000
	}
	if r.MaxDurationMS < 1000 || r.MaxDurationMS > 120000 {
		return Request{}, errors.New("maxDurationMs must be between 1000 and 120000")
	}
	for _, patterns := range [][]string{r.Include, r.Exclude} {
		if len(patterns) > maximumPatterns {
			return Request{}, errors.New("include and exclude accept at most 20 patterns each")
		}
		for _, pattern := range patterns {
			if !strings.HasPrefix(pattern, "/") || len(pattern) > maximumPatternLen {
				return Request{}, errors.New("path patterns must start with / and be at most 200 characters")
			}
		}
	}
	if r.Depth == 0 {
		r.Depth = defaultDepth
	}
	if r.Depth < 1 || r.Depth > maximumDepth {
		return Request{}, errors.New("depth must be between 1 and 5")
	}
	switch r.Render {
	case "":
		r.Render = renderNever
	case renderNever, renderAuto, renderAlways:
	default:
		return Request{}, errors.New("render must be never, auto, or always")
	}
	if r.Explore && r.Render == renderNever {
		return Request{}, errors.New("explore needs render auto or always")
	}
	return r, nil
}

type Report struct {
	URL             string              `json:"url"`
	Outcome         string              `json:"outcome"`
	URLs            []Entry             `json:"urls"`
	Summary         Summary             `json:"summary"`
	Warnings        []string            `json:"warnings,omitempty"`
	Endpoints       []string            `json:"endpoints,omitempty"`
	EndpointMethods map[string][]string `json:"endpointMethods,omitempty"`
	Templates       []Template          `json:"templates,omitempty"`
	Pages           []Page              `json:"pages,omitzero"`
}

type Entry struct {
	URL          string `json:"url"`
	Source       string `json:"source"`
	LastModified string `json:"lastModified,omitempty"`
}

type Summary struct {
	URLsFound     int   `json:"urlsFound"`
	SitemapsRead  int   `json:"sitemapsRead"`
	PagesCrawled  int   `json:"pagesCrawled"`
	PagesRendered int   `json:"pagesRendered,omitempty"`
	RobotsSkipped int   `json:"robotsSkipped,omitempty"`
	DurationMS    int64 `json:"durationMs"`
	Limited       bool  `json:"limited"`
}

const (
	sourceSitemap  = "sitemap"
	sourcePage     = "page"
	sourceLink     = "link"
	sourceRendered = "rendered"
	sourceExplore  = "explore"
)
