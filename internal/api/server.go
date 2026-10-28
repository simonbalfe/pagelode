package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/simonbalfe/pagelode/pkg/discovery"
	"github.com/simonbalfe/pagelode/pkg/emails"
	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/google"
	"github.com/simonbalfe/pagelode/pkg/site"
	"github.com/simonbalfe/pagelode/pkg/sitemap"
	"github.com/simonbalfe/pagelode/pkg/tech"
)

const maximumRequestBytes = 16 << 10

type Server struct {
	emailFinder    *emails.Service
	mapper         *sitemap.Service
	extractor      *fetch.Service
	discoverer     *discovery.Service
	google         *google.Service
	extractLimiter *fetch.Limiter
	routes         *fetch.Routes
	timeout        time.Duration
	logger         *slog.Logger
}

func New(extractor *fetch.Service, discoverer *discovery.Service, extractLimiter *fetch.Limiter, routes *fetch.Routes, timeout time.Duration, logger *slog.Logger) *Server {
	return &Server{
		extractor:      extractor,
		discoverer:     discoverer,
		extractLimiter: extractLimiter,
		routes:         routes,
		timeout:        timeout,
		logger:         logger,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /extract", s.extract)
	mux.HandleFunc("POST /check", s.check)
	mux.HandleFunc("POST /discover", s.discover)
	mux.HandleFunc("POST /emails", s.emails)
	mux.HandleFunc("POST /google", s.googleSearch)
	mux.HandleFunc("POST /map", s.siteMap)
	return mux
}

func (s *Server) health(response http.ResponseWriter, _ *http.Request) {
	writeJSON(response, http.StatusOK, map[string]any{
		"ok":            true,
		"service":       "pagelode",
		"engines":       []string{"tls", "patchright", "capsolver"},
		"learnedRoutes": s.routes.Size(),
		"limits": map[string]any{
			"extraction": s.extractLimiter.Snapshot(),
		},
	})
}

func (s *Server) extract(response http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(response, request.Body, maximumRequestBytes)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	input := struct {
		URL         string `json:"url"`
		MaxChars    *int   `json:"maxChars"`
		Mode        string `json:"mode"`
		Scroll      int    `json:"scroll"`
		Engine      string `json:"engine"`
		WaitFor     string `json:"waitFor"`
		ImageAlt    bool   `json:"imageAlt"`
		KeepChrome  bool   `json:"keepChrome"`
		Toggles     bool   `json:"toggles"`
		BlockAssets bool   `json:"blockAssets"`
		Tech        bool   `json:"tech"`
	}{}
	if err := decoder.Decode(&input); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := ensureEOF(decoder); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return
	}

	options := fetch.DefaultOptions()
	options.Mode = fetch.Mode(input.Mode)
	options.Scroll = input.Scroll
	options.Engine = fetch.Engine(input.Engine)
	options.WaitFor = input.WaitFor
	options.ImageAlt = input.ImageAlt
	options.KeepChrome = input.KeepChrome
	options.Toggles = input.Toggles
	options.BlockAssets = input.BlockAssets
	if input.MaxChars != nil {
		options.MaxCharacters = *input.MaxChars
	}

	ctx, cancel := context.WithTimeout(request.Context(), s.timeout)
	defer cancel()
	var (
		result fetch.Result
		err    error
	)
	started := time.Now()
	limitErr := s.extractLimiter.Run(ctx, func() error {
		result, err = s.extractor.Extract(ctx, input.URL, options)
		return err
	})
	if limitErr != nil {
		switch {
		case errors.Is(limitErr, fetch.ErrSaturated):
			response.Header().Set("Retry-After", "1")
			writeJSON(response, http.StatusTooManyRequests, map[string]string{"error": "PageLode queue is full"})
		case errors.Is(limitErr, context.Canceled), errors.Is(limitErr, context.DeadlineExceeded):
			writeJSON(response, http.StatusRequestTimeout, map[string]string{"error": "extraction timed out"})
		default:
			writeJSON(response, http.StatusBadRequest, map[string]string{"error": limitErr.Error()})
		}
		return
	}

	s.logger.Info("extract completed",
		"outcome", result.Outcome,
		"provider", result.Provider,
		"attempts", len(result.Attempts),
		"duration_ms", time.Since(started).Milliseconds(),
		"host", hostname(input.URL),
	)
	if input.Tech {
		writeJSON(response, http.StatusOK, struct {
			fetch.Result
			Tech []tech.Finding `json:"tech"`
		}{result, site.Technologies(result)})
		return
	}
	writeJSON(response, http.StatusOK, result)
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("extra JSON value")
	}
	return fmt.Errorf("decode trailing JSON: %w", err)
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	if err := json.NewEncoder(response).Encode(value); err != nil {
		slog.Error("write response", "error", err)
	}
}

func hostname(value string) string {
	if !strings.Contains(value, "://") {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "invalid"
	}
	return parsed.Hostname()
}
