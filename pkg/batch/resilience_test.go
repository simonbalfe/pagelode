package batch

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

func TestSafeExtractRecoversFromPanic(t *testing.T) {
	t.Parallel()
	_, err, panicked := safeExtract(func() (fetch.Result, error) {
		panic("nil html node")
	})
	if !panicked || err == nil || !strings.Contains(err.Error(), "nil html node") {
		t.Fatalf("safeExtract(panic) = err:%v panicked:%v, want panic error", err, panicked)
	}
	res, err, panicked := safeExtract(func() (fetch.Result, error) {
		return fetch.Result{Outcome: "ok"}, nil
	})
	if panicked || err != nil || res.Outcome != "ok" {
		t.Fatalf("safeExtract(ok) = %+v, %v, %v", res, err, panicked)
	}
}

func TestCircuitBreaker(t *testing.T) {
	t.Parallel()
	thresholds := DefaultBreakerThresholds()

	belowMin := BreakerCounts{Processed: 50, Failed: 50}
	if err := CheckCircuitBreaker(belowMin, thresholds); err != nil {
		t.Fatalf("below min sites should not trip: %v", err)
	}
	healthy := BreakerCounts{Processed: 1000, Done: 700, Dead: 200, Failed: 100, TimedOut: 50}
	if err := CheckCircuitBreaker(healthy, thresholds); err != nil {
		t.Fatalf("healthy batch should not trip: %v", err)
	}
	highFail := BreakerCounts{Processed: 1000, Done: 150, Failed: 850}
	if err := CheckCircuitBreaker(highFail, thresholds); err == nil {
		t.Fatal("85% failed should trip circuit breaker")
	}
	highTimeout := BreakerCounts{Processed: 1000, Done: 700, Failed: 300, TimedOut: 260}
	if err := CheckCircuitBreaker(highTimeout, thresholds); err == nil {
		t.Fatal("26% timed out should trip circuit breaker")
	}
	deadSpike := BreakerCounts{Processed: 1000, Done: 350, Dead: 650}
	if err := CheckCircuitBreaker(deadSpike, thresholds); err == nil {
		t.Fatal("65% dead should trip circuit breaker")
	}
}

func TestHardPoolWriterRecordsJSONL(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	writer := NewHardPoolStream(&buf)
	if err := writer.Record(HardPoolEntry{URL: "https://blocked.example/", Stage: httpQueue, Outcome: "failed", StatusCode: 403, Detail: "cloudflare"}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	var decoded HardPoolEntry
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &decoded); err != nil {
		t.Fatalf("unmarshal hard pool entry: %v", err)
	}
	if decoded.URL != "https://blocked.example/" || decoded.StatusCode != 403 || decoded.RecordedAt.IsZero() {
		t.Errorf("decoded = %+v", decoded)
	}
}

func TestExtractTarPartsStreamsSplitArchives(t *testing.T) {
	t.Parallel()
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	files := map[string]string{
		"html/a.html": "<html><body>alpha</body></html>",
		"html/b.html": "<html><body>beta</body></html>",
	}
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	raw := archive.Bytes()
	mid := len(raw) / 2
	srcDir := t.TempDir()
	part0 := filepath.Join(srcDir, "html.tar.part-00")
	part1 := filepath.Join(srcDir, "html.tar.part-01")
	if err := os.WriteFile(part0, raw[:mid], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(part1, raw[mid:], 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsTarPart(part0) || !IsTarPart("html/all.tar") || IsTarPart("sites/data.parquet") {
		t.Error("IsTarPart mismatch")
	}

	dest := t.TempDir()
	if err := ExtractTarParts([]string{part1, part0}, dest); err != nil {
		t.Fatalf("ExtractTarParts() error = %v", err)
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, string(got), want)
		}
	}
}

func TestExtractTarReaderRejectsPathTraversal(t *testing.T) {
	t.Parallel()
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	if err := tw.WriteHeader(&tar.Header{Name: "../escape.txt", Mode: 0o644, Size: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("evil")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ExtractTarReader(&archive, t.TempDir()); err == nil || !strings.Contains(err.Error(), "unsafe tar path") {
		t.Errorf("ExtractTarReader(traversal) error = %v, want unsafe tar path", err)
	}
}
