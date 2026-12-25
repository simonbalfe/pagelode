package shard

import (
	"archive/tar"
	"context"
	"os"
	"path/filepath"
	"testing"
)

type stubObjects struct {
	keys []string
}

func (s stubObjects) PutFile(context.Context, string, string) error  { return nil }
func (s stubObjects) PutBytes(context.Context, string, []byte) error { return nil }
func (s stubObjects) GetFile(context.Context, string, string) error  { return nil }
func (s stubObjects) GetBytes(context.Context, string) ([]byte, error) {
	return nil, os.ErrNotExist
}
func (s stubObjects) Exists(context.Context, string) (bool, error) { return false, nil }
func (s stubObjects) List(context.Context, string) ([]string, error) {
	return s.keys, nil
}
func (s stubObjects) Remove(context.Context, string) error { return nil }

func TestPendingDetectFiltersAndSkipsDone(t *testing.T) {
	objects := stubObjects{keys: []string{
		"runs/test/out/shard=00001/_done.json",
		"runs/test/out/shard=00001/_detect_done.json",
		"runs/test/out/shard=00002/_done.json",
		"runs/test/out/shard=00003/_done.json",
		"runs/test/out/shard=00004/_done.json",
	}}
	pending, total, err := pendingDetect(context.Background(), objects, DetectOptions{
		Run:  "runs/test",
		From: 1,
		To:   3,
	})
	if err != nil {
		t.Fatalf("pendingDetect: %v", err)
	}
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if len(pending) != 2 || pending[0] != 2 || pending[1] != 3 {
		t.Fatalf("pending = %v, want [2 3]", pending)
	}
}

func TestExtractTarRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "bad.tar")
	file, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := tar.NewWriter(file)
	if err := writer.WriteHeader(&tar.Header{Name: "../escape.txt", Size: 2, Mode: 0o644}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("hi")); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	_ = file.Close()

	if err := extractTar(tarPath, filepath.Join(dir, "out")); err == nil {
		t.Fatal("expected error for path traversal tar entry")
	}
}
