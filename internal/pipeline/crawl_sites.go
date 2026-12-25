package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

func CrawlSites(ctx context.Context, configuration config.Config, input string, out string, selected Selection, crawled func(model.Snapshot) error) error {
	recrawl, err := recrawlFilter(selected.Recrawl)
	if err != nil {
		return err
	}
	inputs, err := ReadInputs(input)
	if err != nil {
		return err
	}
	crawler, err := newCrawler(configuration)
	if err != nil {
		return err
	}
	resumed, options, err := resumeState(configuration, out, inputs, recrawl)
	if err != nil {
		return err
	}
	if err := store.Compact(out, resumed, options); err != nil {
		return err
	}
	inputs = slices.DeleteFunc(inputs, func(current crawl.Input) bool { return resumed.Done[current.CompanyID] })
	if selected.Shuffle {
		Shuffle(inputs, selected.Seed)
	}
	writer, err := store.Create(out, store.Options{Format: configuration.Format, Batch: configuration.ParquetBatch}, store.SitesFile, store.PagesFile, store.LinksFile, store.KnownFilesFile)
	if err != nil {
		return err
	}
	failures := crawlConcurrently(ctx, configuration, crawler, writer, inputs, crawled)
	failures = append(failures, writer.Close())
	return errors.Join(append(failures, ctx.Err())...)
}

func resumeState(configuration config.Config, out string, inputs []crawl.Input, recrawl func(model.Site) bool) (store.Resumed, store.ResumeOptions, error) {
	companies := make([]string, len(inputs))
	for index, current := range inputs {
		companies[index] = current.CompanyID
	}
	options := store.ResumeOptions{Recrawl: recrawl, Format: configuration.Format, KeepCrawls: configuration.KeepCrawls}
	resumed, err := store.Resume(out, companies, options)
	return resumed, options, err
}

func crawlConcurrently(ctx context.Context, configuration config.Config, crawler *crawl.Crawler, writer *store.Writer, inputs []crawl.Input, crawled func(model.Snapshot) error) []error {
	jobs := make(chan crawl.Input)
	var group sync.WaitGroup
	var failures []error
	var failuresMutex sync.Mutex
	for range configuration.Concurrency {
		group.Add(1)
		go func() {
			defer group.Done()
			for current := range jobs {
				if err := crawlOne(ctx, configuration, crawler, writer, current, crawled); err != nil {
					failuresMutex.Lock()
					failures = append(failures, err)
					failuresMutex.Unlock()
				}
			}
		}()
	}
	enqueue(ctx, jobs, inputs)
	close(jobs)
	group.Wait()
	return failures
}

func enqueue(ctx context.Context, jobs chan<- crawl.Input, inputs []crawl.Input) {
	for _, current := range inputs {
		select {
		case jobs <- current:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			return
		}
	}
}

func crawlOne(ctx context.Context, configuration config.Config, crawler *crawl.Crawler, writer *store.Writer, input crawl.Input, crawled func(model.Snapshot) error) error {
	started := time.Now().UTC()
	var lastErr error
	for attempt := range configuration.MaxAttempts {
		input.Attempt = attempt
		output, err := crawler.Crawl(ctx, input)
		if err == nil {
			schedule(&output.Site, time.Now().UTC())
			if err := writeCrawled(writer, output); err != nil {
				return err
			}
			if crawled == nil {
				return nil
			}
			return crawled(model.Snapshot{Site: output.Site, Pages: output.Pages, Links: output.Links, RSS: output.RSS})
		}
		lastErr = err
		slog.Warn("crawl_failed", "company_id", input.CompanyID, "website", input.Website, "attempt", attempt+1, "error", err.Error())
		if ctx.Err() != nil {
			break
		}
		select {
		case <-time.After(backoff(attempt)):
		case <-ctx.Done():
		}
	}
	site := failedSite(configuration, input, started, lastErr)
	if err := writer.WriteCrawl(site, nil, nil, store.KnownFiles{}); err != nil {
		return err
	}
	if crawled == nil || ctx.Err() != nil {
		return nil
	}
	return crawled(model.Snapshot{Site: site})
}

func writeCrawled(writer *store.Writer, output crawl.Output) error {
	return writer.WriteCrawl(output.Site, output.Pages, output.Links, store.KnownFiles{CompanyID: output.Site.CompanyID, CrawlID: output.Site.CrawlID, Robots: output.Robots, LLMs: output.LLMs, RSS: output.RSS})
}

func failedSite(configuration config.Config, input crawl.Input, started time.Time, lastErr error) model.Site {
	finished := time.Now().UTC()
	return model.Site{CompanyID: input.CompanyID, Website: input.Website, CrawlStatus: model.StatusError, CrawlAttempts: configuration.MaxAttempts, LastError: lastErr.Error(), CrawlStartedAt: started, CrawlFinishedAt: &finished}
}

func backoff(attempt int) time.Duration {
	return time.Duration(5<<(2*attempt)) * time.Second
}

func schedule(site *model.Site, now time.Time) {
	var next time.Time
	switch site.CrawlStatus {
	case model.StatusDead:
		if site.CrawlAttempts <= 1 {
			next = now.Add(24 * time.Hour)
		} else {
			next = now.AddDate(0, 0, 30)
		}
	case model.StatusParked, model.StatusBlocked, model.StatusRedirectedUnrelated:
		next = now.AddDate(0, 0, 30)
	default:
		next = now.AddDate(0, 0, 90)
	}
	site.NextCrawlAt = &next
}
