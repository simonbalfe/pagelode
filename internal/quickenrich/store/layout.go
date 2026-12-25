package store

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	SitesFile      = "sites.jsonl"
	PagesFile      = "crawl_pages.jsonl"
	LinksFile      = "crawl_links.jsonl"
	AttributesFile = "crawled_company_attributes.jsonl"
	EvidenceFile   = "crawled_company_attribute_evidence.jsonl"
	KnownFilesFile = "known_files.jsonl"
	DefaultBatch   = 10_000
	htmlDirectory  = "html"
	htmlSuffix     = ".html.zst"
	variantMarker  = ".variant."
	rawSuffix      = ".raw.html.zst"
)

type Format string

const (
	JSONL   Format = "jsonl"
	Parquet Format = "parquet"
)

func ParseFormat(raw string) (Format, error) {
	switch format := Format(raw); format {
	case JSONL, Parquet:
		return format, nil
	}
	return "", fmt.Errorf("store: format must be jsonl or parquet, got %q", raw)
}

func (f Format) other() Format {
	if f == Parquet {
		return JSONL
	}
	return Parquet
}

func orDefault(format Format) Format {
	if format == "" {
		return JSONL
	}
	return format
}

func location(directory string, format Format, name string) string {
	if format == Parquet {
		return filepath.Join(directory, tableName(name))
	}
	return filepath.Join(directory, name)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func conflict(directory string, format Format, names []string) error {
	for _, name := range names {
		if exists(location(directory, format.other(), name)) {
			return fmt.Errorf("store: %s already holds %s output for %s; use --format %s or another directory", directory, format.other(), tableName(name), format.other())
		}
	}
	return nil
}

func promote(path string) error {
	if err := os.Rename(path+".tmp", path); err != nil {
		return fmt.Errorf("store: replace %s: %w", path, err)
	}
	return nil
}
