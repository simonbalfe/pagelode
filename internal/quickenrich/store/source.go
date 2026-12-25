package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type source interface {
	next() ([]byte, error)
	close() error
}

func openSource(directory string, format Format, name string) (source, error) {
	if format == Parquet {
		return openParquet(directory, name)
	}
	return openLines(filepath.Join(directory, name))
}

func scan(directory string, format Format, name string, visit func([]byte) error) error {
	opened, err := openSource(directory, format, name)
	if err != nil {
		return err
	}
	return drain(opened, visit)
}

func drain(opened source, visit func([]byte) error) error {
	defer opened.close()
	return each(opened.next, visit)
}

func each[T any](next func() (T, error), visit func(T) error) error {
	for {
		item, err := next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := visit(item); err != nil {
			return err
		}
	}
}

type lineSource struct {
	path    string
	file    *os.File
	scanner *bufio.Scanner
}

func openLines(path string) (*lineSource, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 64<<20)
	scanner.Split(completeLines)
	return &lineSource{path: path, file: file, scanner: scanner}, nil
}

func completeLines(data []byte, atEOF bool) (int, []byte, error) {
	advance, line, err := bufio.ScanLines(data, atEOF)
	if atEOF && len(data) > 0 && !bytes.Contains(data[:advance], []byte{'\n'}) && !json.Valid(line) {
		return len(data), nil, nil
	}
	return advance, line, err
}

func (l *lineSource) next() ([]byte, error) {
	for l.scanner.Scan() {
		if len(l.scanner.Bytes()) > 0 {
			return l.scanner.Bytes(), nil
		}
	}
	if err := l.scanner.Err(); err != nil {
		return nil, fmt.Errorf("store: scan %s: %w", l.path, err)
	}
	return nil, io.EOF
}

func (l *lineSource) close() error {
	return l.file.Close()
}

func ScanTable(directory string, name string, visit func([]byte) error) error {
	format, err := detectFormat(directory)
	if err != nil {
		return err
	}
	return scan(directory, format, name, visit)
}
