package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/llm"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

func DetectSites(ctx context.Context, configuration config.Config, in string, out string, useLLM bool) error {
	return DetectSitesWithProgress(ctx, configuration, in, out, useLLM, nil)
}

func DetectSitesWithProgress(ctx context.Context, configuration config.Config, in string, out string, useLLM bool, onProgress func(done int)) error {
	classifier, err := NewClassifier(configuration, useLLM)
	if err != nil {
		return err
	}
	reader, err := store.Open(in)
	if err != nil {
		return err
	}
	defer reader.Close()
	writer, err := store.Create(out, store.Options{Fresh: true, Format: configuration.Format, Batch: configuration.ParquetBatch, Attributes: AttributeColumns()}, store.SitesFile, store.AttributesFile, store.EvidenceFile)
	if err != nil {
		return err
	}
	failures := detectAll(ctx, reader, writer, classifier, max(configuration.DetectConcurrency, 1), onProgress)
	failures = append(failures, writer.Close())
	return errors.Join(append(failures, ctx.Err())...)
}

type detection struct {
	site     model.Site
	row      map[string]any
	evidence []model.Evidence
}

func detectAll(ctx context.Context, reader *store.Reader, writer *store.Writer, classifier detect.Classifier, workers int, onProgress func(done int)) []error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan detection, workers*2)
	written := make(chan error, 1)
	go func() {
		written <- writeResults(writer, results, cancel, onProgress)
	}()
	readFailure := dispatch(ctx, reader, classifier, workers, results)
	close(results)
	return []error{readFailure, <-written}
}

func dispatch(ctx context.Context, reader *store.Reader, classifier detect.Classifier, workers int, results chan<- detection) error {
	slots := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var readErr error
	for ctx.Err() == nil {
		snapshot, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			readErr = err
			break
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return nil
		}
		wg.Add(1)
		go func(snap model.Snapshot) {
			defer wg.Done()
			defer func() { <-slots }()
			results <- detectSnapshot(ctx, classifier, snap)
		}(snapshot)
	}
	wg.Wait()
	return readErr
}

func writeResults(writer *store.Writer, results <-chan detection, stop context.CancelFunc, onProgress func(done int)) error {
	var failure error
	count := 0
	for result := range results {
		if failure != nil {
			continue
		}
		if failure = writer.WriteDetection(result.site, result.row, result.evidence); failure != nil {
			stop()
			continue
		}
		count++
		if onProgress != nil {
			onProgress(count)
		}
	}
	return failure
}

func DetectOne(ctx context.Context, writer *store.Writer, classifier detect.Classifier, snapshot model.Snapshot) error {
	result := detectSnapshot(ctx, classifier, snapshot)
	return writer.WriteDetection(result.site, result.row, result.evidence)
}

func detectSnapshot(ctx context.Context, classifier detect.Classifier, snapshot model.Snapshot) (out detection) {
	if !snapshot.Site.Detectable() {
		return detection{site: snapshot.Site, row: terminalRow(snapshot)}
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			detect.Forget(snapshot.Site.CrawlID)
			slog.Error("detect_panic", "company_id", snapshot.Site.CompanyID, "panic", fmt.Sprint(recovered))
			site := snapshot.Site
			site.LastError = fmt.Sprintf("detect panic: %v", recovered)
			out = detection{site: site, row: terminalRow(snapshot)}
		}
	}()
	now := time.Now().UTC()
	ctx, spent := llm.MeterCost(ctx)
	result, err := detect.Run(ctx, snapshot, classifier, now)
	detect.Forget(snapshot.Site.CrawlID)
	site := snapshot.Site
	site.LLMCostUSD = spent()
	if err != nil {
		slog.Warn("llm_failed", "company_id", site.CompanyID, "error", err.Error())
		site.LastError = err.Error()
	}
	site.CrawlStatus = model.StatusDetected
	site.DetectedAt = &now
	return detection{site: site, row: result.Row, evidence: result.Evidence}
}

func terminalRow(snapshot model.Snapshot) map[string]any {
	site := snapshot.Site
	return map[string]any{
		"company_id":       site.CompanyID,
		"crawl_id":         site.CrawlID,
		"detector_version": detect.Version,
		"crawl_status":     site.CrawlStatus,
		"is_live":          site.IsLive,
		"final_domain":     site.FinalDomain,
		"is_parked_domain": site.IsParkedDomain,
	}
}

func AttributeColumns() []store.Column {
	columns := []store.Column{
		{Name: "company_id", Kind: store.Text},
		{Name: "crawl_id", Kind: store.Text},
		{Name: "detected_at", Kind: store.Timestamp},
		{Name: "detector_version", Kind: store.Text},
		{Name: "crawl_status", Kind: store.Text},
	}
	kinds := map[detect.Kind]store.Kind{detect.Bool: store.Boolean, detect.List: store.JSON, detect.Int: store.Integer, detect.Number: store.Float, detect.Text: store.Text}
	for _, attribute := range detect.Attributes {
		columns = append(columns, store.Column{Name: attribute.Name, Kind: kinds[attribute.Kind]})
	}
	return columns
}
