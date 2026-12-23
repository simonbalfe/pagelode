package batch

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

const (
	DefaultBreakerMinSites       int64   = 100
	DefaultBreakerMaxFailureRate float64 = 0.80
	DefaultBreakerMaxTimeoutRate float64 = 0.25
	DefaultBreakerMaxDeadRate    float64 = 0.60
)

type BreakerThresholds struct {
	MinSites       int64
	MaxFailureRate float64
	MaxTimeoutRate float64
	MaxDeadRate    float64
}

func DefaultBreakerThresholds() BreakerThresholds {
	return BreakerThresholds{
		MinSites:       DefaultBreakerMinSites,
		MaxFailureRate: DefaultBreakerMaxFailureRate,
		MaxTimeoutRate: DefaultBreakerMaxTimeoutRate,
		MaxDeadRate:    DefaultBreakerMaxDeadRate,
	}
}

func (t BreakerThresholds) withDefaults() BreakerThresholds {
	if t.MinSites <= 0 {
		t.MinSites = DefaultBreakerMinSites
	}
	if t.MaxFailureRate <= 0 {
		t.MaxFailureRate = DefaultBreakerMaxFailureRate
	}
	if t.MaxTimeoutRate <= 0 {
		t.MaxTimeoutRate = DefaultBreakerMaxTimeoutRate
	}
	if t.MaxDeadRate <= 0 {
		t.MaxDeadRate = DefaultBreakerMaxDeadRate
	}
	return t
}

type BreakerCounts struct {
	Processed int64
	Done      int64
	Dead      int64
	Failed    int64
	TimedOut  int64
}

func (s *Stats) Snapshot() BreakerCounts {
	done := s.Done.Load()
	dead := s.Dead.Load()
	failed := s.Failed.Load()
	return BreakerCounts{
		Processed: done + dead + failed,
		Done:      done,
		Dead:      dead,
		Failed:    failed,
		TimedOut:  s.TimedOut.Load(),
	}
}

func CheckCircuitBreaker(counts BreakerCounts, thresholds BreakerThresholds) error {
	thresholds = thresholds.withDefaults()
	if counts.Processed < thresholds.MinSites {
		return nil
	}
	failureRate := float64(counts.Failed) / float64(counts.Processed)
	if failureRate >= thresholds.MaxFailureRate {
		return fmt.Errorf("batch circuit breaker tripped: %d of %d URLs (%.1f%%) failed", counts.Failed, counts.Processed, failureRate*100)
	}
	timeoutRate := float64(counts.TimedOut) / float64(counts.Processed)
	if timeoutRate >= thresholds.MaxTimeoutRate {
		return fmt.Errorf("batch circuit breaker tripped: %d of %d URLs (%.1f%%) timed out", counts.TimedOut, counts.Processed, timeoutRate*100)
	}
	deadRate := float64(counts.Dead) / float64(counts.Processed)
	if deadRate >= thresholds.MaxDeadRate {
		return fmt.Errorf("batch circuit breaker tripped: %d of %d URLs (%.1f%%) marked dead", counts.Dead, counts.Processed, deadRate*100)
	}
	return nil
}

type Heartbeat struct {
	Owner          string    `json:"owner"`
	Done           int64     `json:"done"`
	Dead           int64     `json:"dead"`
	Failed         int64     `json:"failed"`
	TimedOut       int64     `json:"timed_out"`
	Panics         int64     `json:"panics"`
	NeedsBrowser   int64     `json:"needs_browser"`
	ElapsedSeconds float64   `json:"elapsed_seconds"`
	Rate           float64   `json:"rate"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type HardPoolEntry struct {
	URL        string    `json:"url"`
	Stage      string    `json:"stage"`
	Outcome    string    `json:"outcome"`
	StatusCode int       `json:"status_code,omitempty"`
	Detail     string    `json:"detail,omitempty"`
	RecordedAt time.Time `json:"recorded_at"`
}

type HardPoolWriter struct {
	mu      sync.Mutex
	file    *os.File
	encoder *json.Encoder
}

func NewHardPoolWriter(path string) (*HardPoolWriter, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("batch: open hard pool %s: %w", path, err)
	}
	return &HardPoolWriter{file: file, encoder: json.NewEncoder(file)}, nil
}

func NewHardPoolStream(w io.Writer) *HardPoolWriter {
	return &HardPoolWriter{encoder: json.NewEncoder(w)}
}

func (w *HardPoolWriter) Record(entry HardPoolEntry) error {
	if w == nil {
		return nil
	}
	if entry.RecordedAt.IsZero() {
		entry.RecordedAt = time.Now().UTC()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.encoder.Encode(entry)
}

func (w *HardPoolWriter) Close() error {
	if w == nil || w.file == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file.Close()
}
