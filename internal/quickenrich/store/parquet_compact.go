package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/parquet-go/parquet-go"
)

func compactParquet(directory string, name string, keep func([]byte) (bool, error)) error {
	paths, err := parts(filepath.Join(directory, tableName(name)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	only := map[string]bool{"company_id": true, "crawl_id": true, "current_crawl_id": true}
	for _, path := range paths {
		if err := compactPart(path, only, keep); err != nil {
			return err
		}
	}
	return nil
}

func compactPart(path string, only map[string]bool, keep func([]byte) (bool, error)) error {
	decisions, dropped, err := decide(path, only, keep)
	if err != nil {
		return err
	}
	switch dropped {
	case 0:
		return nil
	case len(decisions):
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("store: remove %s: %w", path, err)
		}
		return nil
	}
	return rewritePart(path, decisions)
}

func decide(path string, only map[string]bool, keep func([]byte) (bool, error)) ([]bool, int, error) {
	var decisions []bool
	dropped := 0
	err := drain(newParquetSource([]string{path}, only), func(line []byte) error {
		ok, err := keep(line)
		if err != nil {
			return err
		}
		if !ok {
			dropped++
		}
		decisions = append(decisions, ok)
		return nil
	})
	return decisions, dropped, err
}

func rewritePart(path string, decisions []bool) error {
	temporary := path + ".tmp"
	output, err := os.Create(temporary)
	if err != nil {
		return fmt.Errorf("store: create %s: %w", temporary, err)
	}
	writeErr := writeKept(output, path, decisions)
	closeErr := output.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		os.Remove(temporary)
		return fmt.Errorf("store: compact %s: %w", path, err)
	}
	return promote(path)
}

func writeKept(output io.Writer, path string, decisions []bool) error {
	source := newParquetSource([]string{path}, nil)
	var writer *parquet.Writer
	index := 0
	writeErr := drainRows(source, func(row parquet.Row) error {
		ok := decisions[index]
		index++
		if !ok {
			return nil
		}
		if writer == nil {
			writer = newParquetWriter(output, source.schema)
		}
		_, err := writer.WriteRows([]parquet.Row{row})
		return err
	})
	if writer == nil {
		return writeErr
	}
	return errors.Join(writeErr, writer.Close())
}

func drainRows(source *parquetSource, visit func(parquet.Row) error) error {
	defer source.close()
	return each(source.nextRow, visit)
}
