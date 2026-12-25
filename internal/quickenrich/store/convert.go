package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/parquet-go/parquet-go"
)

const convertPartRows = 500_000

var convertTables = []string{SitesFile, PagesFile, LinksFile, KnownFilesFile, AttributesFile, EvidenceFile}

type sink interface {
	write(row []byte) error
	close() error
}

func Convert(in string, out string, format Format, attributes []Column) error {
	if err := ConvertTables(in, out, format, attributes); err != nil {
		return err
	}
	return copyHTML(in, out)
}

func HTMLDir(directory string) string {
	return filepath.Join(directory, htmlDirectory)
}

func ConvertTables(in string, out string, format Format, attributes []Column) error {
	format = orDefault(format)
	inFormat, err := detectFormat(in)
	if err != nil {
		return err
	}
	names := presentTables(in, inFormat)
	if len(names) == 0 {
		return fmt.Errorf("store: %s holds no tables", in)
	}
	if err := requireEmpty(out); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return fmt.Errorf("store: create %s: %w", out, err)
	}
	failures := make([]error, len(names))
	var group sync.WaitGroup
	for index, name := range names {
		group.Go(func() { failures[index] = convertTable(in, inFormat, out, format, name, attributes) })
	}
	group.Wait()
	return errors.Join(failures...)
}

func presentTables(directory string, format Format) []string {
	var names []string
	for _, name := range convertTables {
		if exists(location(directory, format, name)) {
			names = append(names, name)
		}
	}
	return names
}

func requireEmpty(directory string) error {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: read %s: %w", directory, err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("store: %s is not empty", directory)
	}
	return nil
}

func convertTable(in string, inFormat Format, out string, format Format, name string, attributes []Column) error {
	opened, err := openSource(in, inFormat, name)
	if err != nil {
		return err
	}
	if name == AttributesFile {
		attributes, err = withInputColumns(in, inFormat, attributes)
		if err != nil {
			opened.close()
			return err
		}
	}
	target, err := openSink(out, format, name, attributes)
	if err != nil {
		opened.close()
		return err
	}
	copyErr := drain(opened, target.write)
	if err := errors.Join(copyErr, target.close()); err != nil {
		return fmt.Errorf("store: convert %s: %w", tableName(name), err)
	}
	return nil
}

func withInputColumns(in string, inFormat Format, attributes []Column) ([]Column, error) {
	known := map[string]bool{}
	for _, column := range attributes {
		known[column.Name] = true
	}
	extra := map[string]bool{}
	err := scan(in, inFormat, AttributesFile, func(row []byte) error {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(row, &fields); err != nil {
			return err
		}
		for name := range fields {
			if !known[name] {
				extra[name] = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: scan %s columns: %w", tableName(AttributesFile), err)
	}
	columns := slices.Clone(attributes)
	for _, name := range slices.Sorted(maps.Keys(extra)) {
		columns = append(columns, Column{Name: name, Kind: JSON})
	}
	return columns, nil
}

func openSink(directory string, format Format, name string, attributes []Column) (sink, error) {
	if format == Parquet {
		return openParquetSink(directory, name, attributes)
	}
	return openLineSink(filepath.Join(directory, name))
}

type lineSink struct {
	file   *os.File
	buffer *bufio.Writer
}

func openLineSink(path string) (*lineSink, error) {
	file, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("store: create %s: %w", path, err)
	}
	return &lineSink{file: file, buffer: bufio.NewWriterSize(file, 1<<20)}, nil
}

func (l *lineSink) write(row []byte) error {
	if _, err := l.buffer.Write(row); err != nil {
		return err
	}
	return l.buffer.WriteByte('\n')
}

func (l *lineSink) close() error {
	return errors.Join(l.buffer.Flush(), l.file.Close())
}

type parquetSink struct {
	directory string
	table     *table
	pipeline  *rowPipeline
	part      int
	rows      int
}

func openParquetSink(directory string, name string, attributes []Column) (*parquetSink, error) {
	columns, err := columnsFor(name, attributes)
	if err != nil {
		return nil, err
	}
	if err := preparePartDirectory(location(directory, Parquet, name), true); err != nil {
		return nil, err
	}
	sink := &parquetSink{directory: directory, table: newTable(name, columns), part: 1}
	sink.pipeline = newRowPipeline(sink.table, sink.writeRows)
	return sink, nil
}

func (p *parquetSink) write(row []byte) error {
	return p.pipeline.add(row)
}

func (p *parquetSink) writeRows(rows []parquet.Row) error {
	for len(rows) > 0 {
		if p.rows >= convertPartRows {
			if err := p.table.finish(p.directory, p.part); err != nil {
				return err
			}
			p.part++
			p.rows = 0
		}
		count := min(len(rows), convertPartRows-p.rows)
		if err := p.table.writeRows(p.directory, p.part, rows[:count]); err != nil {
			return err
		}
		p.rows += count
		rows = rows[count:]
	}
	return nil
}

func (p *parquetSink) close() error {
	pipelineErr := p.pipeline.close()
	return errors.Join(pipelineErr, p.table.finish(p.directory, p.part))
}

func copyHTML(in string, out string) error {
	root := filepath.Join(in, htmlDirectory)
	if !exists(root) {
		return nil
	}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(in, path)
		if err != nil {
			return err
		}
		target := filepath.Join(out, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("store: %s is not a regular file", path)
		}
		return copyFile(path, target)
	})
}

func copyFile(source string, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("store: open %s: %w", source, err)
	}
	defer input.Close()
	output, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("store: create %s: %w", target, err)
	}
	_, copyErr := io.Copy(output, input)
	if err := errors.Join(copyErr, output.Close()); err != nil {
		return fmt.Errorf("store: copy %s: %w", source, err)
	}
	return nil
}
