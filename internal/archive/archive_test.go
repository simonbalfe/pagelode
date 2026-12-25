package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

type memoryObjects struct {
	mu      sync.Mutex
	objects map[string][]byte
	order   []string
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
	m.order = append(m.order, key)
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

const testBatch = "20261201T000000Z-0000abcd"

func writeTestBatch(t *testing.T, root string, status string) string {
	t.Helper()
	directory := filepath.Join(root, testBatch)
	files := map[string]string{
		batchFile: `{"id":"` + testBatch + `","status":"` + status + `","sites":2,"llm":false,"created_at":"2026-12-01T00:00:00Z"}`,
		filepath.Join("crawl", store.SitesFile): `{"company_id":"c1","website":"acme.example","current_crawl_id":"k1"}` + "\n" +
			`{"company_id":"c2","website":"beta.example","current_crawl_id":"k1"}` + "\n",
		filepath.Join("crawl", store.PagesFile): `{"page_id":"p1","company_id":"c1","crawl_id":"k1","page_type":"home","requested_url":"https://acme.example/"}` + "\n" +
			`{"page_id":"p2","company_id":"c1","crawl_id":"k1","page_type":"pricing","requested_url":"https://acme.example/pricing"}` + "\n",
		filepath.Join("crawl", "html", "k1", "c1", "home.html.zst"): "compressed page",
		filepath.Join("detect", store.SitesFile): `{"company_id":"c1","website":"acme.example","crawl_status":"done","is_live":true,"http_status":200,"final_domain":"acme.example","pages_crawled":2}` + "\n" +
			`{"company_id":"c2","website":"beta.example","crawl_status":"dead","is_live":false}` + "\n",
		filepath.Join("detect", store.AttributesFile): `{"company_id":"c1","crawl_id":"k1","detector_version":"v1","has_blog":true,"certs":["SOC2"]}` + "\n" +
			`{"company_id":"c2","crawl_id":"k1","detector_version":"v1","has_blog":null,"certs":[]}` + "\n",
		filepath.Join("detect", store.EvidenceFile): `{"company_id":"c1","attribute":"has_blog","confidence":"high","method":"code","evidence":[{"rule":"blog.nav","matched":"Blog"}]}` + "\n" +
			`{"company_id":"c2","attribute":"has_blog","confidence":"low","method":"code","null_reason":"site_dead","evidence":null}` + "\n",
	}
	for name, content := range files {
		path := filepath.Join(directory, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func TestUploadedBatchHoldsEverythingTheLoaderNeeds(t *testing.T) {
	directory := writeTestBatch(t, t.TempDir(), "done")
	objects := newMemoryObjects()
	if err := UploadBatch(context.Background(), objects, directory); err != nil {
		t.Fatalf("UploadBatch() error = %v", err)
	}
	prefix := batchPrefix + testBatch + "/"
	for _, key := range []string{prefix + batchFile, prefix + "detect/" + store.AttributesFile + ".zst", prefix + "crawl/" + store.SitesFile + ".zst", prefix + "html/html.tar.part-000", prefix + uploadedMarker} {
		if ok, _ := objects.Exists(context.Background(), key); !ok {
			t.Errorf("missing %s", key)
		}
	}
	if keys, _ := objects.List(context.Background(), prefix+"crawl_pages/"); len(keys) == 0 {
		t.Error("crawl_pages not uploaded as parquet")
	}
	if last := objects.order[len(objects.order)-1]; last != prefix+uploadedMarker {
		t.Errorf("last upload = %s, want the uploaded marker last", last)
	}
	if _, err := os.Stat(filepath.Join(directory, localMarker)); err != nil {
		t.Errorf("local marker missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(directory, workDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("work directory left behind: %v", err)
	}

	work := t.TempDir()
	for _, name := range detectTables {
		if err := objects.GetFile(context.Background(), prefix+"detect/"+name+".zst", filepath.Join(work, name+".zst")); err != nil {
			t.Fatal(err)
		}
	}
	record, err := readBatch(directory)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := buildBatchRows(record, work)
	if err != nil {
		t.Fatalf("buildBatchRows() error = %v", err)
	}
	if len(rows.sites) != 2 || len(rows.values) != 4 {
		t.Fatalf("rows = %d sites, %d values; want 2 and 4", len(rows.sites), len(rows.values))
	}
	blog := rows.values[slices.IndexFunc(rows.values, func(row []any) bool { return row[1] == "c1" && row[2] == "has_blog" })]
	if blog[3] != "true" || blog[4] != "high" || blog[7] != `[{"rule":"blog.nav","matched":"Blog"}]` || blog[8] != "v1" {
		t.Errorf("c1 has_blog row = %v", blog)
	}
	dead := rows.values[slices.IndexFunc(rows.values, func(row []any) bool { return row[1] == "c2" && row[2] == "has_blog" })]
	if dead[3] != nil || dead[6] != "site_dead" || dead[7] != nil {
		t.Errorf("c2 has_blog row = %v, want a null value with its reason", dead)
	}
}

func TestBatchFilesStayUntilPostgresHasThem(t *testing.T) {
	root := t.TempDir()
	directory := writeTestBatch(t, root, "done")
	objects := newMemoryObjects()
	ctx := context.Background()
	if err := SettleBatches(ctx, objects, nil, root); err != nil {
		t.Fatalf("SettleBatches() error = %v", err)
	}
	if _, err := os.Stat(directory); err != nil {
		t.Fatalf("batch removed before it was loaded: %v", err)
	}
	if ids := pending(must(objects.List(ctx, batchPrefix)), batchPrefix); !slices.Equal(ids, []string{testBatch}) {
		t.Fatalf("pending = %v, want the uploaded batch", ids)
	}
	if err := putMarker(ctx, objects, batchPrefix+testBatch+"/"+loadedMarker, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if err := SettleBatches(ctx, objects, nil, root); err != nil {
		t.Fatalf("SettleBatches() error = %v", err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("batch still on disk after it was loaded: %v", err)
	}
	if ids := pending(must(objects.List(ctx, batchPrefix)), batchPrefix); len(ids) != 0 {
		t.Errorf("pending after load = %v, want none", ids)
	}
}

func TestUnfinishedBatchesAreLeftAlone(t *testing.T) {
	root := t.TempDir()
	directory := writeTestBatch(t, root, "running")
	objects := newMemoryObjects()
	if err := SettleBatches(context.Background(), objects, nil, root); err != nil {
		t.Fatalf("SettleBatches() error = %v", err)
	}
	if keys, _ := objects.List(context.Background(), ""); len(keys) != 0 {
		t.Errorf("uploaded %v for a running batch", keys)
	}
	if _, err := os.Stat(directory); err != nil {
		t.Errorf("running batch removed: %v", err)
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func TestKeptAuditRunSurvivesTheSweep(t *testing.T) {
	root := t.TempDir()
	objects := newMemoryObjects()
	ctx := context.Background()
	for _, name := range []string{"kept", "done"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, localMarker), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := putMarker(ctx, objects, auditPrefix+name+"/"+loadedMarker, map[string]any{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "kept", keepMarker), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SweepAudits(ctx, objects, root); err != nil {
		t.Fatalf("SweepAudits() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "kept")); err != nil {
		t.Errorf("run saved with --keep was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "done")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("loaded run still on disk: %v", err)
	}
}

func TestRestoreRebuildsARunFromItsParts(t *testing.T) {
	var packed bytes.Buffer
	zipped := gzip.NewWriter(&packed)
	writer := tar.NewWriter(zipped)
	content := []byte(`{"seed":1}`)
	if err := writer.WriteHeader(&tar.Header{Name: "run-a/plan.json", Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	writer.Write(content)
	writer.Close()
	zipped.Close()
	objects := newMemoryObjects()
	ctx := context.Background()
	data := packed.Bytes()
	half := len(data) / 2
	objects.PutBytes(ctx, auditPrefix+"run-a/run-a.tar.gz.part-000", data[:half])
	objects.PutBytes(ctx, auditPrefix+"run-a/run-a.tar.gz.part-001", data[half:])
	run := filepath.Join(t.TempDir(), "run-a")
	if err := RestoreAudit(ctx, objects, run); err != nil {
		t.Fatalf("RestoreAudit() error = %v", err)
	}
	got, err := os.ReadFile(filepath.Join(run, "plan.json"))
	if err != nil || string(got) != string(content) {
		t.Errorf("restored plan.json = %q, %v; want %q", got, err, content)
	}
}
