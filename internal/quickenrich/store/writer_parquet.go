package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func (w *Writer) openTables(options Options, names []string) error {
	for _, name := range names {
		columns, err := columnsFor(name, options.Attributes)
		if err != nil {
			return err
		}
		path := location(w.directory, Parquet, name)
		if err := preparePartDirectory(path, options.Fresh); err != nil {
			return err
		}
		last, err := lastPart(path)
		if err != nil {
			return err
		}
		w.part = max(w.part, last)
		w.tables[name] = newTable(name, columns)
		if name != SitesFile {
			w.order = append(w.order, name)
		}
	}
	if w.tables[SitesFile] != nil {
		w.order = append(w.order, SitesFile)
	}
	w.part++
	return nil
}

func preparePartDirectory(path string, fresh bool) error {
	if fresh {
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("store: remove %s: %w", path, err)
		}
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return fmt.Errorf("store: create %s: %w", path, err)
	}
	stale, err := filepath.Glob(filepath.Join(path, "*.tmp"))
	if err != nil {
		return fmt.Errorf("store: list %s: %w", path, err)
	}
	for _, file := range stale {
		if err := os.Remove(file); err != nil {
			return fmt.Errorf("store: remove %s: %w", file, err)
		}
	}
	return nil
}

func (w *Writer) rotate() error {
	var failures []error
	for _, name := range w.order {
		failures = append(failures, w.tables[name].finish(w.directory, w.part))
	}
	w.part++
	w.sites = 0
	return errors.Join(failures...)
}
