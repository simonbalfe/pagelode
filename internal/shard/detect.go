package shard

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/simonbalfe/pagelode/internal/archive"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/pipeline"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	detectDownloadConcurrency = 8
	detectUploadConcurrency   = 8
)

type DetectOptions struct {
	Run   string
	Work  string
	Shard int
	From  int
	To    int
	LLM   bool
}

type DetectMarker struct {
	Run             string    `json:"run"`
	Shard           int       `json:"shard"`
	DetectorVersion string    `json:"detector_version"`
	LLM             bool      `json:"llm"`
	StartedAt       time.Time `json:"started_at"`
	FinishedAt      time.Time `json:"finished_at"`
	DownloadSeconds float64   `json:"download_seconds"`
	DetectSeconds   float64   `json:"detect_seconds"`
	UploadSeconds   float64   `json:"upload_seconds"`
}

func Detect(ctx context.Context, configuration config.Config, objects archive.Objects, options DetectOptions) error {
	if options.Run == "" || options.Work == "" {
		return errors.New("shard: detect needs a run and a work directory")
	}
	alerts := newAlerter(configuration.SlackWebhookURL, configuration.SlackBotToken, configuration.SlackChannel)
	telemetry := newTelemetry(configuration.TelemetryURL, configuration.TelemetryKey)
	pending, total, err := pendingDetect(ctx, objects, options)
	if err != nil {
		alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s detect failed to list shards: %v", options.Run, err))
		return err
	}
	slog.Info("shards_detect_pending", "run", options.Run, "pending", len(pending), "total", total)
	if len(pending) > 0 {
		alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s detect started: %d pending of %d shards", options.Run, len(pending), total))
	}
	cfg := configuration
	cfg.Format = store.Parquet
	if cfg.DetectConcurrency < runtime.NumCPU() {
		cfg.DetectConcurrency = runtime.NumCPU()
	}
	for _, number := range pending {
		if exists, err := objects.Exists(ctx, detectDoneKey(options.Run, number)); err == nil && exists {
			continue
		}
		if err := detectOneShard(ctx, cfg, objects, telemetry, options, number); err != nil {
			alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s detect stopped on shard %d: %v", options.Run, number, err))
			return err
		}
	}
	slog.Info("shards_detect_complete", "run", options.Run, "processed", len(pending))
	alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s detect complete: %d shards done", options.Run, len(pending)))
	return nil
}

func pendingDetect(ctx context.Context, objects archive.Objects, options DetectOptions) ([]int, int, error) {
	keys, err := objects.List(ctx, root(options.Run)+outDir)
	if err != nil {
		return nil, 0, err
	}
	crawled := map[int]bool{}
	detected := map[int]bool{}
	for _, key := range keys {
		if number, ok := doneNumber(key); ok {
			crawled[number] = true
		}
		if number, ok := detectDoneNumber(key); ok {
			detected[number] = true
		}
	}
	var all []int
	for number := range crawled {
		if options.Shard != 0 && number != options.Shard {
			continue
		}
		if options.From != 0 && number < options.From {
			continue
		}
		if options.To != 0 && number > options.To {
			continue
		}
		all = append(all, number)
	}
	slices.Sort(all)
	var pending []int
	for _, number := range all {
		if !detected[number] {
			pending = append(pending, number)
		}
	}
	return pending, len(all), nil
}

func detectOneShard(ctx context.Context, configuration config.Config, objects archive.Objects, telemetry telemetryClient, options DetectOptions, number int) error {
	started := time.Now().UTC()
	base := filepath.Join(localDir(options.Work, options.Run, number), "detect")
	inDir := filepath.Join(base, "in")
	outDir := filepath.Join(base, "out")
	_ = os.RemoveAll(base)
	defer os.RemoveAll(base)
	if err := os.MkdirAll(inDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	dlStart := time.Now()
	if err := downloadShardForDetect(ctx, objects, options.Run, number, inDir); err != nil {
		return err
	}
	dlSeconds := time.Since(dlStart).Seconds()
	detStart := time.Now()
	var sitesDone atomic.Int64
	pingStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(pingEvery)
		defer ticker.Stop()
		for {
			select {
			case <-pingStop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				done := int(sitesDone.Load())
				elapsed := time.Since(detStart).Seconds()
				rate := 0.0
				if elapsed > 0 && done > 0 {
					rate = float64(done) / elapsed
				}
				telemetry.ping(ctx, livePing{
					Run:          options.Run,
					Shard:        number,
					SitesDone:    done,
					Rate:         rate,
					CrawlSeconds: elapsed,
				})
			}
		}
	}()
	detErr := pipeline.DetectSitesWithProgress(ctx, configuration, inDir, outDir, options.LLM, func(done int) {
		sitesDone.Store(int64(done))
	})
	close(pingStop)
	if detErr != nil {
		return detErr
	}
	detSeconds := time.Since(detStart).Seconds()
	upStart := time.Now()
	if err := uploadDetectOutputs(ctx, objects, options.Run, number, outDir); err != nil {
		return err
	}
	upSeconds := time.Since(upStart).Seconds()
	marker := DetectMarker{
		Run:             options.Run,
		Shard:           number,
		DetectorVersion: detect.Version,
		LLM:             options.LLM,
		StartedAt:       started,
		FinishedAt:      time.Now().UTC(),
		DownloadSeconds: dlSeconds,
		DetectSeconds:   detSeconds,
		UploadSeconds:   upSeconds,
	}
	body, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	if err := objects.PutBytes(ctx, detectDoneKey(options.Run, number), append(body, '\n')); err != nil {
		return err
	}
	slog.Info("shard_detect_done", "run", options.Run, "shard", number, "download_s", dlSeconds, "detect_s", detSeconds, "upload_s", upSeconds)
	return nil
}

func downloadShardForDetect(ctx context.Context, objects archive.Objects, run string, number int, inDir string) error {
	prefix := outPrefix(run, number)
	keys, err := objects.List(ctx, prefix)
	if err != nil {
		return err
	}
	var downloadKeys []string
	for _, key := range keys {
		rel := strings.TrimPrefix(key, prefix)
		if isDetectInput(rel) {
			downloadKeys = append(downloadKeys, key)
		}
	}
	var tarParts []string
	var tarMu sync.Mutex
	var firstErr error
	var errOnce sync.Once
	setErr := func(e error) {
		if e != nil {
			errOnce.Do(func() { firstErr = e })
		}
	}
	slots := make(chan struct{}, detectDownloadConcurrency)
	var wg sync.WaitGroup
	for _, key := range downloadKeys {
		rel := strings.TrimPrefix(key, prefix)
		wg.Add(1)
		slots <- struct{}{}
		go func(k string, r string) {
			defer wg.Done()
			defer func() { <-slots }()
			if isHTMLTarPart(r) {
				target := filepath.Join(inDir, "_tars", path.Base(r))
				if err := objects.GetFile(ctx, k, target); err != nil {
					setErr(err)
					return
				}
				tarMu.Lock()
				tarParts = append(tarParts, target)
				tarMu.Unlock()
				return
			}
			target := filepath.Join(inDir, filepath.FromSlash(r))
			setErr(objects.GetFile(ctx, k, target))
		}(key, rel)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if len(tarParts) > 0 {
		slices.Sort(tarParts)
		if err := extractTarParts(tarParts, inDir); err != nil {
			return err
		}
	}
	_ = os.RemoveAll(filepath.Join(inDir, "_tars"))
	return nil
}

func isHTMLTarPart(rel string) bool {
	return strings.HasPrefix(rel, "html/") && (strings.HasSuffix(rel, ".tar") || strings.Contains(path.Base(rel), ".tar.part-"))
}

func isDetectInput(rel string) bool {
	for _, dir := range []string{"sites/", "crawl_pages/", "crawl_links/", "known_files/"} {
		if strings.HasPrefix(rel, dir) && strings.HasSuffix(rel, ".parquet") {
			return true
		}
	}
	return isHTMLTarPart(rel)
}

func extractTarParts(paths []string, dest string) error {
	var files []*os.File
	var readers []io.Reader
	defer func() {
		for _, f := range files {
			_ = f.Close()
		}
	}()
	for _, p := range paths {
		file, err := os.Open(p)
		if err != nil {
			return err
		}
		files = append(files, file)
		readers = append(readers, file)
	}
	return extractTarReader(io.MultiReader(readers...), dest)
}

func extractTar(tarPath string, dest string) error {
	return extractTarParts([]string{tarPath}, dest)
}

func extractTarReader(stream io.Reader, dest string) error {
	reader := tar.NewReader(stream)
	cleanDest := filepath.Clean(dest) + string(os.PathSeparator)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(header.Name))
		if !strings.HasPrefix(filepath.Clean(target), cleanDest) {
			return fmt.Errorf("shard: unsafe tar path %q", header.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, reader)
		if err := errors.Join(copyErr, out.Close()); err != nil {
			return err
		}
	}
}

func uploadDetectOutputs(ctx context.Context, objects archive.Objects, run string, number int, outDir string) error {
	mappings := []struct {
		local  string
		remote string
	}{
		{filepath.Join(outDir, "crawled_company_attributes"), outPrefix(run, number) + "attributes/"},
		{filepath.Join(outDir, "crawled_company_attribute_evidence"), outPrefix(run, number) + "evidence/"},
	}
	type item struct {
		path string
		key  string
	}
	var items []item
	for _, mapping := range mappings {
		entries, err := os.ReadDir(mapping.local)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".parquet") {
				continue
			}
			items = append(items, item{
				path: filepath.Join(mapping.local, entry.Name()),
				key:  mapping.remote + entry.Name(),
			})
		}
	}
	var firstErr error
	var errOnce sync.Once
	slots := make(chan struct{}, detectUploadConcurrency)
	var wg sync.WaitGroup
	for _, current := range items {
		wg.Add(1)
		slots <- struct{}{}
		go func(entry item) {
			defer wg.Done()
			defer func() { <-slots }()
			if err := objects.PutFile(ctx, entry.key, entry.path); err != nil {
				errOnce.Do(func() { firstErr = err })
			}
		}(current)
	}
	wg.Wait()
	return firstErr
}
