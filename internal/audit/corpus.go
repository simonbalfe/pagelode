package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	corpusCrawl  = "corpus/crawl"
	corpusDetect = "corpus/detect"
	htmlSuffix   = ".html.zst"
)

type tableKeys struct {
	CompanyID string `json:"company_id"`
	CrawlID   string `json:"crawl_id"`
	SiteCrawl string `json:"current_crawl_id"`
	HTMLPath  string `json:"html_path"`
}

func buildCorpus(run string, crawl string, detected string, plan Plan) error {
	crawlIDs := map[string]bool{}
	for _, site := range plan.Sites {
		crawlIDs[site.CrawlID] = true
	}
	outCrawl, outDetect := filepath.Join(run, corpusCrawl), filepath.Join(run, corpusDetect)
	for _, directory := range []string{outCrawl, outDetect} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return fmt.Errorf("audit: corpus: %w", err)
		}
	}
	tables := []struct {
		from, to, name string
		optional       bool
	}{
		{crawl, outCrawl, store.SitesFile, false},
		{crawl, outCrawl, store.PagesFile, false},
		{crawl, outCrawl, store.LinksFile, false},
		{crawl, outCrawl, store.KnownFilesFile, true},
		{detected, outDetect, store.AttributesFile, false},
		{detected, outDetect, store.EvidenceFile, false},
	}
	for _, table := range tables {
		err := filterTable(table.from, table.to, table.name, crawlIDs)
		if table.optional && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func filterTable(from string, to string, name string, crawlIDs map[string]bool) error {
	output, err := os.Create(filepath.Join(to, name))
	if err != nil {
		return fmt.Errorf("audit: corpus %s: %w", name, err)
	}
	defer output.Close()
	return store.ScanTable(from, name, func(line []byte) error {
		var keys tableKeys
		if err := json.Unmarshal(line, &keys); err != nil {
			return fmt.Errorf("audit: corpus %s: %w", name, err)
		}
		if !crawlIDs[keys.CrawlID] && !crawlIDs[keys.SiteCrawl] {
			return nil
		}
		if keys.HTMLPath != "" {
			if err := copyHTML(from, to, keys.HTMLPath); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(output, "%s\n", line); err != nil {
			return fmt.Errorf("audit: corpus %s: %w", name, err)
		}
		return nil
	})
}

func copyHTML(from string, to string, relative string) error {
	base := strings.TrimSuffix(relative, htmlSuffix)
	matches, err := filepath.Glob(filepath.Join(from, base) + ".*")
	if err != nil {
		return fmt.Errorf("audit: corpus html: %w", err)
	}
	if len(matches) == 0 {
		return fmt.Errorf("audit: %s has no HTML for %s; copy the crawl's html directory first", from, relative)
	}
	target := filepath.Dir(filepath.Join(to, relative))
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("audit: corpus html: %w", err)
	}
	for _, match := range matches {
		if err := copyFile(match, filepath.Join(target, filepath.Base(match))); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from string, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("audit: corpus html: %w", err)
	}
	defer source.Close()
	target, err := os.Create(to)
	if err != nil {
		return fmt.Errorf("audit: corpus html: %w", err)
	}
	defer target.Close()
	if _, err := io.Copy(target, source); err != nil {
		return fmt.Errorf("audit: corpus html: %w", err)
	}
	return nil
}
