package archive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type failingObjects struct{ *memoryObjects }

func (f failingObjects) PutFile(ctx context.Context, key string, path string) error {
	if key == "bad" {
		return errors.New("put refused")
	}
	return f.memoryObjects.PutFile(ctx, key, path)
}

func TestUploadsReportAFailedPutAndKeepItsFile(t *testing.T) {
	directory := t.TempDir()
	path := func(name string) string {
		full := filepath.Join(directory, name)
		if err := os.WriteFile(full, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		return full
	}
	uploads := newUploads(context.Background(), failingObjects{newMemoryObjects()})
	good, bad := path("good"), path("bad")
	if err := uploads.put("good", good, true); err != nil {
		t.Fatal(err)
	}
	if err := uploads.put("bad", bad, true); err != nil {
		t.Fatal(err)
	}
	if err := uploads.wait(); err == nil {
		t.Fatal("a failed upload must be reported")
	}
	if _, err := os.Stat(bad); err != nil {
		t.Fatal("a file that did not upload must stay on disk")
	}
}
