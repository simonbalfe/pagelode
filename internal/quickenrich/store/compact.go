package store

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func compactTable(directory string, format Format, name string, keep func([]byte) (bool, error)) error {
	if format == Parquet {
		return compactParquet(directory, name, keep)
	}
	return compact(filepath.Join(directory, name), keep)
}

func compact(path string, keep func([]byte) (bool, error)) error {
	opened, err := openLines(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	output, err := os.Create(temporary)
	if err != nil {
		opened.close()
		return fmt.Errorf("store: create %s: %w", temporary, err)
	}
	copyErr := copyKept(opened, output, keep)
	closeErr := output.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		os.Remove(temporary)
		return fmt.Errorf("store: compact %s: %w", path, err)
	}
	return promote(path)
}

func copyKept(opened *lineSource, output *os.File, keep func([]byte) (bool, error)) error {
	buffer := bufio.NewWriterSize(output, 1<<20)
	scanErr := drain(opened, func(line []byte) error {
		ok, err := keep(line)
		if err != nil || !ok {
			return err
		}
		if _, err := buffer.Write(line); err != nil {
			return err
		}
		return buffer.WriteByte('\n')
	})
	return errors.Join(scanErr, buffer.Flush())
}
