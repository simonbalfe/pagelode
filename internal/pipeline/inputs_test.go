package pipeline

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadInputsStripsSingleColumnHeaders(t *testing.T) {
	for _, header := range []string{"url", "domain", "website", "URL"} {
		path := filepath.Join(t.TempDir(), header+".csv")
		content := "\"" + header + "\"\n\"example.com\"\n\"acme.io\"\n"
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", header, err)
		}
		got, err := ReadInputs(path)
		if err != nil {
			t.Fatalf("ReadInputs(%s): %v", header, err)
		}
		if len(got) != 2 || got[0].Website != "example.com" || got[1].Website != "acme.io" {
			t.Fatalf("header %q: got %+v", header, got)
		}
	}
}

func TestReadInputsKeepsHeaderlessCSV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain.csv")
	if err := os.WriteFile(path, []byte("example.com\nacme.io\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := ReadInputs(path)
	if err != nil {
		t.Fatalf("ReadInputs: %v", err)
	}
	if len(got) != 2 || got[0].Website != "example.com" {
		t.Fatalf("got %+v", got)
	}
}
