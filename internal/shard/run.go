package shard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/simonbalfe/pagelode/internal/archive"
	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/pipeline"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	uploadAttempts = 5
	uploadBackoff  = 15 * time.Second
	stateEvery     = 30 * time.Second
	stateFile      = "state.json"
	inputFile      = "input.csv"
	crawlDir       = "crawl"
	uploadDir      = "upload"
)

type RunOptions struct {
	Run   string
	Work  string
	Shard int
	From  int
	To    int
	Hold  bool
}

type Marker struct {
	Run            string    `json:"run"`
	Shard          int       `json:"shard"`
	StartedAt      time.Time `json:"started_at"`
	CrawledAt      time.Time `json:"crawled_at"`
	UploadedAt     time.Time `json:"uploaded_at"`
	CrawlSeconds   float64   `json:"crawl_seconds"`
	UploadSeconds  float64   `json:"upload_seconds"`
	SitesPerSecond float64   `json:"sites_per_second"`
	Restarts       int       `json:"restarts"`
	Counts
}

type state struct {
	StartedAt    time.Time  `json:"started_at"`
	CrawlSeconds float64    `json:"crawl_seconds"`
	Restarts     int        `json:"restarts"`
	CrawledAt    *time.Time `json:"crawled_at,omitempty"`
}

type runner struct {
	configuration config.Config
	objects       archive.Objects
	options       RunOptions
	alerts        alerter
	telemetry     telemetryClient
	total         int
}

func Run(ctx context.Context, configuration config.Config, objects archive.Objects, options RunOptions) error {
	if options.Run == "" || options.Work == "" {
		return errors.New("shard: run needs a run and a work directory")
	}
	configuration.Format = store.JSONL
	current := runner{
		configuration: configuration,
		objects:       objects,
		options:       options,
		alerts:        newAlerter(configuration.SlackWebhookURL, configuration.SlackBotToken, configuration.SlackChannel),
		telemetry:     newTelemetry(configuration.TelemetryURL, configuration.TelemetryKey),
	}
	pending, total, err := current.pending(ctx)
	if err != nil {
		current.alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s failed to list shards: %v", options.Run, err))
		return err
	}
	current.total = total
	slog.Info("shards_pending", "run", options.Run, "pending", len(pending), "total", total)
	if len(pending) > 0 {
		current.alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s started: %d pending of %d shards", options.Run, len(pending), total))
	}
	var upload chan error
	for index, number := range pending {
		if exists, err := objects.Exists(ctx, doneKey(options.Run, number)); err == nil && exists {
			continue
		}
		if err := current.crawl(ctx, number, len(pending)-index); err != nil {
			combined := errors.Join(err, wait(upload))
			current.alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s stopped on shard %d: %v", options.Run, number, combined))
			return combined
		}
		if err := wait(upload); err != nil {
			current.alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s stopped: %v", options.Run, err))
			return err
		}
		upload = make(chan error, 1)
		go func() { upload <- current.upload(ctx, number) }()
	}
	if err := wait(upload); err != nil {
		current.alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s stopped: %v", options.Run, err))
		return err
	}
	slog.Info("shards_complete", "run", options.Run, "total", total)
	current.alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s complete: all %d shards done", options.Run, total))
	if options.Hold {
		<-ctx.Done()
	}
	return nil
}

func wait(upload chan error) error {
	if upload == nil {
		return nil
	}
	return <-upload
}

func (r runner) pending(ctx context.Context) ([]int, int, error) {
	keys, err := r.objects.List(ctx, shardsPrefix(r.options.Run))
	if err != nil {
		return nil, 0, err
	}
	var all []int
	for _, key := range keys {
		number, ok := shardNumber(key)
		if !ok {
			continue
		}
		if r.options.Shard != 0 && number != r.options.Shard {
			continue
		}
		if r.options.From != 0 && number < r.options.From {
			continue
		}
		if r.options.To != 0 && number > r.options.To {
			continue
		}
		all = append(all, number)
	}
	if len(all) == 0 {
		return nil, 0, fmt.Errorf("shard: no shards under %s", shardsPrefix(r.options.Run))
	}
	slices.Sort(all)
	done, err := doneShards(ctx, r.objects, r.options.Run)
	if err != nil {
		return nil, 0, err
	}
	var pending []int
	for _, number := range all {
		if !done[number] {
			pending = append(pending, number)
			continue
		}
		if err := os.RemoveAll(r.dir(number)); err != nil {
			return nil, 0, err
		}
	}
	return pending, len(all), nil
}

func doneShards(ctx context.Context, objects archive.Objects, run string) (map[int]bool, error) {
	keys, err := objects.List(ctx, root(run)+outDir)
	if err != nil {
		return nil, err
	}
	done := map[int]bool{}
	for _, key := range keys {
		if number, ok := doneNumber(key); ok {
			done[number] = true
		}
	}
	return done, nil
}

func (r runner) dir(number int) string {
	return localDir(r.options.Work, r.options.Run, number)
}

func (r runner) crawl(ctx context.Context, number int, remaining int) error {
	directory := r.dir(number)
	current, existed, err := readState(directory)
	if err != nil {
		return err
	}
	if current.CrawledAt != nil {
		return nil
	}
	if existed {
		current.Restarts++
	}
	input := filepath.Join(directory, inputFile)
	if err := r.fetchInput(ctx, number, input); err != nil {
		return err
	}
	slog.Info("shard_crawl", "shard", number, "restarts", current.Restarts)
	base, segment := current.CrawlSeconds, time.Now()
	var mutex sync.Mutex
	save := func() error {
		mutex.Lock()
		defer mutex.Unlock()
		current.CrawlSeconds = base + time.Since(segment).Seconds()
		return writeState(directory, current)
	}
	sitesPath := filepath.Join(directory, crawlDir, store.SitesFile)
	beat := func() {
		mutex.Lock()
		elapsed := base + time.Since(segment).Seconds()
		restarts := current.Restarts
		mutex.Unlock()
		r.writeHeartbeat(ctx, Heartbeat{
			Run:          r.options.Run,
			Shard:        number,
			Pending:      remaining,
			Total:        r.total,
			SitesDone:    countLines(sitesPath),
			Restarts:     restarts,
			CrawlSeconds: elapsed,
			UpdatedAt:    time.Now().UTC(),
		})
	}
	ping := func() {
		mutex.Lock()
		elapsed := base + time.Since(segment).Seconds()
		mutex.Unlock()
		done := countLines(sitesPath)
		rate := 0.0
		if elapsed > 1 {
			rate = float64(done) / elapsed
		}
		r.telemetry.ping(ctx, livePing{
			Run:          r.options.Run,
			Shard:        number,
			SitesDone:    done,
			Rate:         rate,
			CrawlSeconds: elapsed,
		})
	}
	if err := save(); err != nil {
		return err
	}
	beat()
	ping()
	stop := make(chan struct{})
	var ticking sync.WaitGroup
	ticking.Go(func() {
		stateTicker := time.NewTicker(stateEvery)
		beatTicker := time.NewTicker(heartbeatEvery)
		pingTicker := time.NewTicker(pingEvery)
		defer stateTicker.Stop()
		defer beatTicker.Stop()
		defer pingTicker.Stop()
		for {
			select {
			case <-stateTicker.C:
				if err := save(); err != nil {
					slog.Warn("shard_state", "shard", number, "error", err.Error())
				}
			case <-beatTicker.C:
				beat()
			case <-pingTicker.C:
				ping()
			case <-stop:
				return
			}
		}
	})
	crawlErr := pipeline.CrawlSites(ctx, r.configuration, input, filepath.Join(directory, crawlDir), pipeline.Selection{}, nil)
	close(stop)
	ticking.Wait()
	if err := errors.Join(crawlErr, save()); err != nil {
		return err
	}
	finished := time.Now().UTC()
	current.CrawledAt = &finished
	return writeState(directory, current)
}

func (r runner) writeHeartbeat(ctx context.Context, beat Heartbeat) {
	encoded, err := json.Marshal(beat)
	if err != nil {
		return
	}
	beatCtx, cancel := context.WithTimeout(ctx, alertTimeout)
	defer cancel()
	if err := r.objects.PutBytes(beatCtx, heartbeatKey(r.options.Run), encoded); err != nil {
		slog.Warn("shard_heartbeat_failed", "shard", beat.Shard, "error", err.Error())
	}
}

func (r runner) fetchInput(ctx context.Context, number int, input string) error {
	if _, err := os.Stat(input); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(input), 0o755); err != nil {
		return err
	}
	if err := r.objects.GetFile(ctx, shardKey(r.options.Run, number), input+".tmp"); err != nil {
		return err
	}
	return os.Rename(input+".tmp", input)
}

func (r runner) upload(ctx context.Context, number int) error {
	directory := r.dir(number)
	current, _, err := readState(directory)
	if err != nil {
		return err
	}
	crawled := filepath.Join(directory, crawlDir)
	counts, poolCSV, err := analyzeCrawl(crawled)
	if err != nil {
		return fmt.Errorf("shard: count shard %d: %w", number, err)
	}
	started := time.Now()
	prefix := outPrefix(r.options.Run, number)
	err = retry(ctx, func() error {
		work := filepath.Join(directory, uploadDir)
		if err := os.RemoveAll(work); err != nil {
			return err
		}
		defer os.RemoveAll(work)
		if err := archive.RemovePrefix(ctx, r.objects, prefix); err != nil {
			return err
		}
		if err := archive.UploadCrawl(ctx, r.objects, crawled, work, prefix); err != nil {
			return err
		}
		return r.objects.PutBytes(ctx, hardPoolKey(r.options.Run, number), poolCSV)
	})
	if err != nil {
		return fmt.Errorf("shard: upload shard %d: %w", number, err)
	}
	marker := newMarker(r.options.Run, number, current, counts, started)
	encoded, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	if err := r.objects.PutBytes(ctx, doneKey(r.options.Run, number), encoded); err != nil {
		return err
	}
	slog.Info("shard_done", "shard", number, "sites", marker.Sites, "crawl_seconds", int(marker.CrawlSeconds), "sites_per_second", marker.SitesPerSecond, "upload_seconds", int(marker.UploadSeconds), "hard_pool", marker.HardPool)
	if err := os.RemoveAll(directory); err != nil {
		return err
	}
	if err := checkCircuitBreaker(number, counts); err != nil {
		return err
	}
	if number == 1 || number%10 == 0 {
		r.alerts.notify(ctx, fmt.Sprintf("[quickenrich] %s shard %d/%d done: %d sites at %.1f/s (upload %ds, hard pool %d = %.1f%%)", r.options.Run, number, r.total, marker.Sites, marker.SitesPerSecond, int(marker.UploadSeconds), marker.HardPool, percent(marker.HardPool, marker.Sites)))
	}
	return nil
}

func newMarker(run string, number int, current state, counts Counts, uploadStarted time.Time) Marker {
	marker := Marker{Run: run, Shard: number, StartedAt: current.StartedAt, UploadedAt: time.Now().UTC(), CrawlSeconds: current.CrawlSeconds, UploadSeconds: time.Since(uploadStarted).Seconds(), Restarts: current.Restarts, Counts: counts}
	if current.CrawledAt != nil {
		marker.CrawledAt = *current.CrawledAt
	}
	if marker.CrawlSeconds > 0 {
		marker.SitesPerSecond = float64(counts.Sites) / marker.CrawlSeconds
	}
	return marker
}

func retry(ctx context.Context, attempt func() error) error {
	var failures error
	for index := range uploadAttempts {
		err := attempt()
		if err == nil {
			return nil
		}
		failures = err
		slog.Warn("shard_upload_failed", "attempt", index+1, "error", err.Error())
		if index == uploadAttempts-1 {
			break
		}
		select {
		case <-time.After(uploadBackoff << index):
		case <-ctx.Done():
			return errors.Join(failures, ctx.Err())
		}
	}
	return failures
}

func readState(directory string) (state, bool, error) {
	raw, err := os.ReadFile(filepath.Join(directory, stateFile))
	if errors.Is(err, os.ErrNotExist) {
		return state{StartedAt: time.Now().UTC()}, false, nil
	}
	if err != nil {
		return state{}, false, err
	}
	var current state
	if err := json.Unmarshal(raw, &current); err != nil {
		return state{}, false, fmt.Errorf("shard: decode %s: %w", stateFile, err)
	}
	return current, true, nil
}

func writeState(directory string, current state) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	encoded, err := json.Marshal(current)
	if err != nil {
		return err
	}
	path := filepath.Join(directory, stateFile)
	if err := os.WriteFile(path+".tmp", encoded, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
