package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanSkipsATornLastLine(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, LinksFile), []byte("{\"a\":1}\n{\"a\":2}\n{\"a\":3,\"b"), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := 0
	if err := scan(directory, JSONL, LinksFile, func([]byte) error { rows++; return nil }); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("got %d rows, want 2", rows)
	}
}

func TestScanKeepsACompleteLastLineWithoutNewline(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, LinksFile), []byte("{\"a\":1}\n{\"a\":2}"), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := 0
	if err := scan(directory, JSONL, LinksFile, func([]byte) error { rows++; return nil }); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("got %d rows, want 2", rows)
	}
}
