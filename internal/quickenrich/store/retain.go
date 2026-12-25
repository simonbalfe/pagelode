package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type crawlDirectory struct {
	path  string
	crawl string
	info  os.FileInfo
}

func retain(directory string, rerun map[string]bool, keep map[string]string, limit int) error {
	owned, err := ownedCrawls(filepath.Join(directory, htmlDirectory), rerun)
	if err != nil {
		return err
	}
	for company, directories := range owned {
		if err := prune(directories, keep[company], limit); err != nil {
			return err
		}
	}
	return nil
}

func ownedCrawls(root string, rerun map[string]bool) (map[string][]crawlDirectory, error) {
	crawls, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: list html: %w", err)
	}
	companies := make(map[string]string, len(rerun))
	for company := range rerun {
		companies[safe(company)] = company
	}
	owned := map[string][]crawlDirectory{}
	for _, crawl := range crawls {
		if !crawl.IsDir() {
			continue
		}
		if err := collectCrawl(owned, root, crawl.Name(), companies); err != nil {
			return nil, err
		}
	}
	return owned, nil
}

func collectCrawl(owned map[string][]crawlDirectory, root string, crawl string, companies map[string]string) error {
	entries, err := os.ReadDir(filepath.Join(root, crawl))
	if err != nil {
		return fmt.Errorf("store: list html: %w", err)
	}
	for _, entry := range entries {
		company, ok := companies[entry.Name()]
		if !ok || !entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("store: stat html: %w", err)
		}
		owned[company] = append(owned[company], crawlDirectory{path: filepath.Join(root, crawl, entry.Name()), crawl: crawl, info: info})
	}
	return nil
}

func prune(directories []crawlDirectory, kept string, limit int) error {
	sort.Slice(directories, func(i, j int) bool {
		if !directories[i].info.ModTime().Equal(directories[j].info.ModTime()) {
			return directories[i].info.ModTime().After(directories[j].info.ModTime())
		}
		return directories[i].crawl > directories[j].crawl
	})
	slots := limit - 1
	for _, current := range directories {
		if kept != "" && current.crawl == safe(kept) {
			continue
		}
		if slots > 0 {
			slots--
			continue
		}
		if err := os.RemoveAll(current.path); err != nil {
			return fmt.Errorf("store: remove html %s: %w", current.path, err)
		}
		os.Remove(filepath.Dir(current.path))
	}
	return nil
}
