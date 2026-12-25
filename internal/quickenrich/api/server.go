package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"time"

	"github.com/simonbalfe/pagelode/internal/archive"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/pipeline"
)

const (
	siteBodyLimit  = 64 << 10
	batchBodyLimit = 64 << 20
)

type SiteRequest struct {
	CompanyID string `json:"company_id"`
	Website   string `json:"website"`
	LLM       bool   `json:"llm"`
}

type BatchRequest struct {
	Sites []SiteRequest `json:"sites"`
	LLM   bool          `json:"llm"`
}

type server struct {
	configuration config.Config
	version       string
	batches       *batchQueue
}

func Serve(ctx context.Context, configuration config.Config, version string) error {
	if len(configuration.APIKeys) == 0 {
		return errors.New("serve needs PAGELODE_API_KEYS")
	}
	queue, err := openBatchQueue(configuration)
	if err != nil {
		return err
	}
	go queue.work(ctx)
	connections, err := archive.Connect(ctx, configuration)
	if err != nil {
		return err
	}
	if connections.Objects != nil {
		go runArchive(ctx, connections, configuration.APIDir, configuration.ArchiveInterval, queue.finished)
	}
	if configuration.PprofAddr != "" {
		go servePprof(configuration.PprofAddr)
	}
	api := &server{configuration: configuration, version: version, batches: queue}
	httpServer := &http.Server{Addr: configuration.APIAddr, Handler: api.routes(), ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- httpServer.ListenAndServe() }()
	slog.Info("api_listening", "addr", configuration.APIAddr, "keys", len(configuration.APIKeys), "batches", configuration.APIDir)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdown)
}

func servePprof(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	slog.Info("pprof_listening", "addr", addr)
	pprofServer := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := pprofServer.ListenAndServe(); err != nil {
		slog.Error("pprof_failed", "addr", addr, "error", err.Error())
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.version})
	})
	mux.Handle("POST /v1/sites", s.authorized(s.createSite))
	mux.Handle("POST /v1/batches", s.authorized(s.createBatch))
	mux.Handle("GET /v1/batches", s.authorized(s.listBatches))
	mux.Handle("GET /v1/batches/{id}", s.authorized(s.getBatch))
	mux.Handle("GET /v1/batches/{id}/results", s.authorized(s.batchResults))
	mux.Handle("GET /v1/batches/{id}/data", s.authorized(s.batchData))
	mux.Handle("GET /v1/batches/{id}/sites/{company}", s.authorized(s.batchSite))
	mux.Handle("GET /v1/batches/{id}/sites/{company}/links", s.authorized(s.batchSiteLinks))
	mux.Handle("GET /v1/batches/{id}/pages/{page}/markdown", s.authorized(s.batchPageMarkdown))
	return mux
}

func (s *server) batchData(w http.ResponseWriter, r *http.Request) {
	id, ok := s.batchID(w, r)
	if !ok {
		return
	}
	data, err := s.batches.data(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Warn("api_write_failed", "error", err.Error())
	}
}

func (s *server) batchSite(w http.ResponseWriter, r *http.Request) {
	id, ok := s.batchID(w, r)
	if !ok {
		return
	}
	detail, err := s.batches.siteDetail(id, r.PathValue("company"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if detail.Site == nil {
		writeError(w, http.StatusNotFound, "site not found in batch")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *server) batchSiteLinks(w http.ResponseWriter, r *http.Request) {
	id, ok := s.batchID(w, r)
	if !ok {
		return
	}
	links, err := s.batches.siteLinks(id, r.PathValue("company"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": links})
}

func (s *server) batchPageMarkdown(w http.ResponseWriter, r *http.Request) {
	id, ok := s.batchID(w, r)
	if !ok {
		return
	}
	markdown, err := s.batches.pageMarkdown(id, r.PathValue("page"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(markdown))
}

func (s *server) authorized(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := s.keyName(r.Header.Get("Authorization"))
		if !ok {
			writeError(w, http.StatusUnauthorized, "missing or unknown API key")
			return
		}
		slog.Info("api_request", "key", name, "method", r.Method, "path", r.URL.Path)
		next(w, r)
	})
}

func (s *server) keyName(header string) (string, bool) {
	for name, key := range s.configuration.APIKeys {
		if subtle.ConstantTimeCompare([]byte(header), []byte("Bearer "+key)) == 1 {
			return name, true
		}
	}
	return "", false
}

func (s *server) createSite(w http.ResponseWriter, r *http.Request) {
	var request SiteRequest
	if !decodeBody(w, r, siteBodyLimit, &request) {
		return
	}
	inputs := requestInputs([]SiteRequest{request})
	if len(inputs) == 0 {
		writeError(w, http.StatusBadRequest, "website is required")
		return
	}
	report, err := pipeline.SiteReport(r.Context(), s.configuration, inputs[0], request.LLM)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *server) createBatch(w http.ResponseWriter, r *http.Request) {
	var request BatchRequest
	if !decodeBody(w, r, batchBodyLimit, &request) {
		return
	}
	inputs := requestInputs(request.Sites)
	if len(inputs) == 0 {
		writeError(w, http.StatusBadRequest, "sites must contain at least one website")
		return
	}
	job, err := s.batches.create(inputs, request.LLM)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *server) listBatches(w http.ResponseWriter, _ *http.Request) {
	jobs, err := s.batches.list()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batches": jobs})
}

func (s *server) getBatch(w http.ResponseWriter, r *http.Request) {
	id, ok := s.batchID(w, r)
	if !ok {
		return
	}
	progress, err := s.batches.progress(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, progress)
}

func (s *server) batchResults(w http.ResponseWriter, r *http.Request) {
	id, ok := s.batchID(w, r)
	if !ok {
		return
	}
	job, err := s.batches.load(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if job.Status != batchDone {
		writeError(w, http.StatusConflict, fmt.Sprintf("batch %s is %s", id, job.Status))
		return
	}
	table := r.URL.Query().Get("table")
	if table == "" {
		table = "attributes"
	}
	path, err := s.batches.resultsFile(id, table)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	http.ServeFile(w, r, path)
}

func (s *server) batchID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !batchIDPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "batch not found")
		return "", false
	}
	if _, err := os.Stat(s.batches.path(id)); err != nil {
		writeError(w, http.StatusNotFound, "batch not found")
		return "", false
	}
	return id, true
}

func requestInputs(sites []SiteRequest) []crawl.Input {
	records := make([][]string, 0, len(sites))
	for _, site := range sites {
		records = append(records, []string{site.CompanyID, site.Website})
	}
	return pipeline.InputsFromRecords(records, 0, 1)
}

func decodeBody(w http.ResponseWriter, r *http.Request, limit int64, out any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		slog.Warn("api_write_failed", "error", err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
