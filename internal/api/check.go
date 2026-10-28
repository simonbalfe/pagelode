package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/simonbalfe/pagelode/pkg/fetch"
	"github.com/simonbalfe/pagelode/pkg/site"
)

func (s *Server) check(response http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(response, request.Body, maximumRequestBytes)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	input := struct {
		URL         string `json:"url"`
		Tech        bool   `json:"tech"`
		English     bool   `json:"english"`
		NoRender    bool   `json:"noRender"`
		BlockAssets bool   `json:"blockAssets"`
	}{}
	if err := decoder.Decode(&input); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := ensureEOF(decoder); err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return
	}

	ctx, cancel := context.WithTimeout(request.Context(), s.timeout)
	defer cancel()
	var report site.Report
	started := time.Now()
	limitErr := s.extractLimiter.Run(ctx, func() error {
		var err error
		report, err = site.New(s.extractor).Check(ctx, input.URL, site.Options{Tech: input.Tech, English: input.English, NoRender: input.NoRender, BlockAssets: input.BlockAssets})
		return err
	})
	if limitErr != nil {
		switch {
		case errors.Is(limitErr, fetch.ErrSaturated):
			response.Header().Set("Retry-After", "1")
			writeJSON(response, http.StatusTooManyRequests, map[string]string{"error": "PageLode queue is full"})
		case errors.Is(limitErr, context.Canceled), errors.Is(limitErr, context.DeadlineExceeded):
			writeJSON(response, http.StatusRequestTimeout, map[string]string{"error": "check timed out"})
		default:
			writeJSON(response, http.StatusBadRequest, map[string]string{"error": limitErr.Error()})
		}
		return
	}

	s.logger.Info("check completed",
		"status", report.Status,
		"duration_ms", time.Since(started).Milliseconds(),
		"host", hostname(input.URL),
	)
	writeJSON(response, http.StatusOK, report)
}
