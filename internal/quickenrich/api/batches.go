package api

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/pipeline"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	batchQueued  = "queued"
	batchRunning = "running"
	batchDone    = "done"
	batchFailed  = "failed"

	batchFile      = "batch.json"
	batchInputFile = "input.csv"
	batchCrawlDir  = "crawl"
	batchDetectDir = "detect"
)

var batchIDPattern = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{8}$`)

type batch struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	Sites      int        `json:"sites"`
	LLM        bool       `json:"llm"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

type batchProgress struct {
	batch
	Crawled  int `json:"crawled"`
	Detected int `json:"detected"`
}

type batchQueue struct {
	configuration config.Config
	directory     string
	mutex         sync.Mutex
	wake          chan struct{}
	finished      chan struct{}
}

func openBatchQueue(configuration config.Config) (*batchQueue, error) {
	if err := os.MkdirAll(configuration.APIDir, 0o755); err != nil {
		return nil, fmt.Errorf("create batch directory: %w", err)
	}
	return &batchQueue{configuration: configuration, directory: configuration.APIDir, wake: make(chan struct{}, 1), finished: make(chan struct{}, 1)}, nil
}

func (q *batchQueue) create(inputs []crawl.Input, useLLM bool) (batch, error) {
	id, err := newBatchID()
	if err != nil {
		return batch{}, err
	}
	if err := os.MkdirAll(q.path(id), 0o755); err != nil {
		return batch{}, fmt.Errorf("create batch %s: %w", id, err)
	}
	if err := writeBatchInputs(filepath.Join(q.path(id), batchInputFile), inputs); err != nil {
		return batch{}, err
	}
	job := batch{ID: id, Status: batchQueued, Sites: len(inputs), LLM: useLLM, CreatedAt: time.Now().UTC()}
	if err := q.save(job); err != nil {
		return batch{}, err
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return job, nil
}

func (q *batchQueue) work(ctx context.Context) {
	for ctx.Err() == nil {
		next, err := q.next()
		if err != nil {
			slog.Error("batch_queue_read_failed", "error", err.Error())
		}
		if next == nil {
			select {
			case <-q.wake:
			case <-time.After(time.Minute):
			case <-ctx.Done():
			}
			continue
		}
		q.run(ctx, *next)
	}
}

func (q *batchQueue) next() (*batch, error) {
	jobs, err := q.list()
	if err != nil {
		return nil, err
	}
	for index := len(jobs) - 1; index >= 0; index-- {
		if jobs[index].Status == batchQueued || jobs[index].Status == batchRunning {
			return &jobs[index], nil
		}
	}
	return nil, nil
}

func (q *batchQueue) run(ctx context.Context, job batch) {
	started := time.Now().UTC()
	job.Status, job.StartedAt, job.Error = batchRunning, &started, ""
	if err := q.save(job); err != nil {
		slog.Error("batch_save_failed", "batch", job.ID, "error", err.Error())
		return
	}
	slog.Info("batch_started", "batch", job.ID, "sites", job.Sites, "llm", job.LLM)
	err := runBatch(ctx, q.configuration, q.path(job.ID), job.LLM)
	if ctx.Err() != nil {
		slog.Info("batch_interrupted", "batch", job.ID)
		return
	}
	finished := time.Now().UTC()
	job.FinishedAt, job.Status = &finished, batchDone
	if err != nil {
		job.Status, job.Error = batchFailed, err.Error()
	}
	if err := q.save(job); err != nil {
		slog.Error("batch_save_failed", "batch", job.ID, "error", err.Error())
	}
	slog.Info("batch_finished", "batch", job.ID, "status", job.Status, "seconds", finished.Sub(started).Seconds())
	select {
	case q.finished <- struct{}{}:
	default:
	}
}

func runBatch(ctx context.Context, configuration config.Config, directory string, useLLM bool) error {
	configuration.Format = store.JSONL
	crawled := filepath.Join(directory, batchCrawlDir)
	detected := filepath.Join(directory, batchDetectDir)
	classifier, err := pipeline.NewClassifier(configuration, useLLM)
	if err != nil {
		return err
	}
	writer, err := store.Create(detected, store.Options{Format: store.JSONL, Attributes: pipeline.AttributeColumns()}, store.SitesFile, store.AttributesFile, store.EvidenceFile)
	if err != nil {
		return err
	}
	detectNow := func(snapshot model.Snapshot) error {
		return pipeline.DetectOne(ctx, writer, classifier, snapshot)
	}
	if err := detectMissing(ctx, crawled, detected, detectNow); err != nil {
		return errors.Join(err, writer.Close())
	}
	err = pipeline.CrawlSites(ctx, configuration, filepath.Join(directory, batchInputFile), crawled, pipeline.Selection{}, detectNow)
	return errors.Join(err, writer.Close())
}

func detectMissing(ctx context.Context, crawled string, detected string, detectNow func(model.Snapshot) error) error {
	if _, err := os.Stat(filepath.Join(crawled, store.SitesFile)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	done, err := companiesIn(filepath.Join(detected, store.SitesFile))
	if err != nil {
		return err
	}
	reader, err := store.Open(crawled)
	if err != nil {
		return err
	}
	defer reader.Close()
	for ctx.Err() == nil {
		snapshot, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if done[snapshot.Site.CompanyID] {
			continue
		}
		if err := detectNow(snapshot); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (q *batchQueue) list() ([]batch, error) {
	entries, err := os.ReadDir(q.directory)
	if err != nil {
		return nil, fmt.Errorf("read batch directory: %w", err)
	}
	jobs := make([]batch, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !batchIDPattern.MatchString(entry.Name()) {
			continue
		}
		job, err := q.load(entry.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	slices.SortFunc(jobs, func(a, b batch) int { return strings.Compare(b.ID, a.ID) })
	return jobs, nil
}

func (q *batchQueue) progress(id string) (batchProgress, error) {
	job, err := q.load(id)
	if err != nil {
		return batchProgress{}, err
	}
	crawled, err := companiesIn(filepath.Join(q.path(id), batchCrawlDir, store.SitesFile))
	if err != nil {
		return batchProgress{}, err
	}
	detected, err := companiesIn(filepath.Join(q.path(id), batchDetectDir, store.AttributesFile))
	if err != nil {
		return batchProgress{}, err
	}
	return batchProgress{batch: job, Crawled: len(crawled), Detected: len(detected)}, nil
}

func (q *batchQueue) load(id string) (batch, error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	raw, err := os.ReadFile(filepath.Join(q.path(id), batchFile))
	if err != nil {
		return batch{}, fmt.Errorf("read batch %s: %w", id, err)
	}
	var job batch
	if err := json.Unmarshal(raw, &job); err != nil {
		return batch{}, fmt.Errorf("decode batch %s: %w", id, err)
	}
	return job, nil
}

func (q *batchQueue) save(job batch) error {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	raw, err := json.MarshalIndent(job, "", "  ")
	if err != nil {
		return err
	}
	temporary := filepath.Join(q.path(job.ID), batchFile+".tmp")
	if err := os.WriteFile(temporary, raw, 0o644); err != nil {
		return fmt.Errorf("write batch %s: %w", job.ID, err)
	}
	return os.Rename(temporary, filepath.Join(q.path(job.ID), batchFile))
}

func (q *batchQueue) path(id string) string {
	return filepath.Join(q.directory, id)
}

func (q *batchQueue) resultsFile(id string, table string) (string, error) {
	files := map[string]string{
		"attributes": filepath.Join(batchDetectDir, store.AttributesFile),
		"evidence":   filepath.Join(batchDetectDir, store.EvidenceFile),
		"sites":      filepath.Join(batchDetectDir, store.SitesFile),
	}
	name, ok := files[table]
	if !ok {
		return "", fmt.Errorf("unknown table %q (use attributes, evidence or sites)", table)
	}
	return filepath.Join(q.path(id), name), nil
}

func newBatchID() (string, error) {
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		return "", fmt.Errorf("batch id: %w", err)
	}
	return time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(suffix), nil
}

func writeBatchInputs(path string, inputs []crawl.Input) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("write batch input: %w", err)
	}
	writer := csv.NewWriter(file)
	records := [][]string{{"company_id", "website"}}
	for _, input := range inputs {
		records = append(records, []string{input.CompanyID, input.Website})
	}
	if err := writer.WriteAll(records); err != nil {
		file.Close()
		return fmt.Errorf("write batch input: %w", err)
	}
	return file.Close()
}

func companiesIn(path string) (map[string]bool, error) {
	seen := map[string]bool{}
	err := eachRow(path, func(line []byte) bool {
		var row struct {
			CompanyID string `json:"company_id"`
		}
		if json.Unmarshal(line, &row) == nil && row.CompanyID != "" {
			seen[row.CompanyID] = true
		}
		return true
	})
	return seen, err
}
