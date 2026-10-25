package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/google"
)

func (s *Server) WithGoogle(service *google.Service) *Server {
	s.google = service
	return s
}

func (s *Server) googleSearch(response http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(response, request.Body, maximumRequestBytes)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input google.Request
	if err := decoder.Decode(&input); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := ensureEOF(decoder); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return
	}
	if strings.TrimSpace(input.Query) == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "query is required"})
		return
	}
	if s.google == nil {
		writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": "google search is not configured"})
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), s.timeout)
	defer cancel()
	result, err := s.google.Search(ctx, input)
	if err != nil {
		switch {
		case errors.Is(err, fetch.ErrSaturated):
			response.Header().Set("Retry-After", "1")
			writeJSON(response, http.StatusTooManyRequests, map[string]string{"error": "PageLode queue is full"})
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(response, http.StatusRequestTimeout, map[string]string{"error": "google search timed out"})
		default:
			s.logger.Warn("google search failed", "error", err)
			writeJSON(response, http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		return
	}
	s.logger.Info("google search completed", "results", len(result.Results), "ai_overview", result.AIOverview != nil && result.AIOverview.Found, "provider", result.Provider)
	writeJSON(response, http.StatusOK, result)
}
