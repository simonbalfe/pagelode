package shard

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

type memoryObjects struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newMemoryObjects() *memoryObjects {
	return &memoryObjects{objects: map[string][]byte{}}
}

func (m *memoryObjects) PutFile(ctx context.Context, key string, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return m.PutBytes(ctx, key, data)
}

func (m *memoryObjects) PutBytes(_ context.Context, key string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = append([]byte(nil), data...)
	return nil
}

func (m *memoryObjects) GetFile(ctx context.Context, key string, path string) error {
	data, err := m.GetBytes(ctx, key)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (m *memoryObjects) GetBytes(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.objects[key]
	if !ok {
		return nil, errors.New("no such key " + key)
	}
	return data, nil
}

func (m *memoryObjects) Exists(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.objects[key]
	return ok, nil
}

func (m *memoryObjects) List(_ context.Context, prefix string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var keys []string
	for key := range m.objects {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys, nil
}

func (m *memoryObjects) Remove(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}

const testRun = "bench/test-run"

func TestSplitShufflesEverySiteIntoShards(t *testing.T) {
	ctx := context.Background()
	objects := newMemoryObjects()
	var input strings.Builder
	input.WriteString("\"id\",\"url\"\n")
	for index := range 25 {
		input.WriteString(strconv.Itoa(index) + ",site" + string(rune('a'+index)) + ".example\n")
	}
	objects.objects["lists/sites.csv"] = []byte(input.String())
	count, err := Split(ctx, objects, "r2:lists/sites.csv", testRun, 10, 7)
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("shards = %d, want 3", count)
	}
	var websites []string
	for number := 1; number <= count; number++ {
		records, err := csv.NewReader(bytes.NewReader(objects.objects[shardKey(testRun, number)])).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		if records[0][0] != "company_id" || records[0][1] != "website" {
			t.Fatalf("header = %v", records[0])
		}
		for _, record := range records[1:] {
			websites = append(websites, record[1])
		}
	}
	if len(websites) != 25 {
		t.Fatalf("sites = %d, want 25", len(websites))
	}
	if slices.IsSorted(websites) {
		t.Fatal("sites were not shuffled")
	}
	if _, err := Split(ctx, objects, "r2:lists/sites.csv", testRun, 10, 7); err == nil {
		t.Fatal("a second split into the same run must fail")
	}
}

func TestPendingSkipsDoneShardsAndClearsTheirLocalFiles(t *testing.T) {
	ctx := context.Background()
	objects := newMemoryObjects()
	work := t.TempDir()
	for number := 1; number <= 3; number++ {
		objects.objects[shardKey(testRun, number)] = []byte("company_id,website\n")
	}
	objects.objects[doneKey(testRun, 2)] = []byte("{}")
	if err := os.MkdirAll(localDir(work, testRun, 2), 0o755); err != nil {
		t.Fatal(err)
	}
	current := runner{objects: objects, options: RunOptions{Run: testRun, Work: work}}
	pending, total, err := current.pending(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || !slices.Equal(pending, []int{1, 3}) {
		t.Fatalf("pending = %v of %d, want [1 3] of 3", pending, total)
	}
	if _, err := os.Stat(localDir(work, testRun, 2)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a done shard's local files must be removed")
	}
	current.options.Shard = 3
	if pending, _, _ := current.pending(ctx); !slices.Equal(pending, []int{3}) {
		t.Fatalf("--shard 3 pending = %v", pending)
	}
}

func TestUploadWritesTablesHTMLAndMarkerThenCleansUp(t *testing.T) {
	ctx := context.Background()
	objects := newMemoryObjects()
	work := t.TempDir()
	current := runner{objects: objects, options: RunOptions{Run: testRun, Work: work}}
	directory := current.dir(4)
	crawled := filepath.Join(directory, crawlDir)
	files := map[string]string{
		store.SitesFile: `{"company_id":"c1","website":"acme.example","current_crawl_id":"k1","crawl_status":"error","crawl_started_at":"2026-11-30T00:00:00Z"}` + "\n" +
			`{"company_id":"c1","website":"acme.example","current_crawl_id":"k2","crawl_status":"pages_crawled","pages_crawled":3,"crawl_started_at":"2026-11-30T00:00:00Z"}` + "\n" +
			`{"company_id":"c2","website":"gone.example","current_crawl_id":"k3","crawl_status":"dead","crawl_started_at":"2026-11-30T00:00:00Z","phase1_evidence":[{"attribute":"is_live","evidence":[{"rule":"live.dns_nxdomain"}]}]}` + "\n",
		store.PagesFile: `{"page_id":"p1","company_id":"c1","crawl_id":"k2","page_type":"home","requested_url":"https://acme.example/"}` + "\n",
		filepath.Join("html", "k2", "c1", "home.html.zst"): "compressed page",
	}
	for name, content := range files {
		path := filepath.Join(crawled, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	crawledAt := time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC)
	if err := writeState(directory, state{StartedAt: crawledAt.Add(-time.Hour), CrawlSeconds: 100, Restarts: 1, CrawledAt: &crawledAt}); err != nil {
		t.Fatal(err)
	}
	objects.objects[outPrefix(testRun, 4)+"stale.parquet"] = []byte("old")
	if err := current.upload(ctx, 4); err != nil {
		t.Fatal(err)
	}
	keys, _ := objects.List(ctx, outPrefix(testRun, 4))
	for _, want := range []string{"sites/part-00001.parquet", "crawl_pages/part-00001.parquet", "html/html.tar.part-000", doneMarker} {
		if !slices.Contains(keys, outPrefix(testRun, 4)+want) {
			t.Fatalf("missing %s in %v", want, keys)
		}
	}
	if slices.Contains(keys, outPrefix(testRun, 4)+"stale.parquet") {
		t.Fatal("stale objects under the shard prefix must be removed")
	}
	var marker Marker
	if err := json.Unmarshal(objects.objects[doneKey(testRun, 4)], &marker); err != nil {
		t.Fatal(err)
	}
	if marker.Sites != 2 || marker.Status["pages_crawled"] != 1 || marker.Status["dead"] != 1 || marker.DeadReasons["live.dns_nxdomain"] != 1 {
		t.Fatalf("marker counts = %+v", marker.Counts)
	}
	if marker.SitesPerSecond != 0.02 || marker.Restarts != 1 || marker.PagesCrawled != 3 {
		t.Fatalf("marker = %+v", marker)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the shard's local directory must be removed after the marker")
	}
	summary, err := Summarize(ctx, objects, testRun)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Done != 1 || summary.Sites != 2 || summary.CrawlRate() != 0.02 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestProjection(t *testing.T) {
	if hours := hoursFor(projectedSites, 100, 10); hours < 8.33 || hours > 8.34 {
		t.Fatalf("30M at 100 sites/s on 10 boxes = %.2f h, want 8.33", hours)
	}
}
