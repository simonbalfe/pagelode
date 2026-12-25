package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"
)

type readColumn struct {
	key   []byte
	name  string
	kind  Kind
	scale time.Duration
}

func readColumns(schema *parquet.Schema) []readColumn {
	var columns []readColumn
	for _, field := range schema.Fields() {
		columns = append(columns, newReadColumn(field))
	}
	return columns
}

func newReadColumn(field parquet.Field) readColumn {
	key, _ := json.Marshal(field.Name())
	typ := field.Type()
	column := readColumn{key: key, name: field.Name(), kind: physicalKind(typ.Kind())}
	if logical := typ.LogicalType(); logical != nil {
		switch value := logical.Value.(type) {
		case *format.JsonType:
			column.kind = JSON
		case *format.TimestampType:
			column.kind = Timestamp
			column.scale = timestampScale(value)
		}
	}
	return column
}

func physicalKind(kind parquet.Kind) Kind {
	switch kind {
	case parquet.Boolean:
		return Boolean
	case parquet.Int32, parquet.Int64:
		return Integer
	case parquet.Float, parquet.Double:
		return Float
	}
	return Text
}

func timestampScale(timestamp *format.TimestampType) time.Duration {
	switch timestamp.Unit.Value.(type) {
	case *format.MilliSeconds:
		return time.Millisecond
	case *format.NanoSeconds:
		return time.Nanosecond
	}
	return time.Microsecond
}

type parquetSource struct {
	paths   []string
	path    string
	only    map[string]bool
	file    *os.File
	reader  *parquet.Reader
	schema  *parquet.Schema
	columns []readColumn
	rows    []parquet.Row
	index   int
	count   int
}

func openParquet(directory string, name string) (*parquetSource, error) {
	paths, err := parts(filepath.Join(directory, tableName(name)))
	if err != nil {
		return nil, err
	}
	return newParquetSource(paths, nil), nil
}

func newParquetSource(paths []string, only map[string]bool) *parquetSource {
	return &parquetSource{paths: paths, only: only, rows: make([]parquet.Row, 256)}
}

func (s *parquetSource) next() ([]byte, error) {
	row, err := s.nextRow()
	if err != nil {
		return nil, err
	}
	return s.encode(row)
}

func (s *parquetSource) nextRow() (parquet.Row, error) {
	for {
		if s.index < s.count {
			s.index++
			return s.rows[s.index-1], nil
		}
		if s.reader != nil {
			if err := s.fill(); err != nil {
				return nil, err
			}
			continue
		}
		if len(s.paths) == 0 {
			return nil, io.EOF
		}
		if err := s.openFile(s.paths[0]); err != nil {
			return nil, err
		}
		s.paths = s.paths[1:]
	}
}

func (s *parquetSource) fill() error {
	count, err := s.reader.ReadRows(s.rows)
	s.index, s.count = 0, count
	if count > 0 {
		return nil
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("store: read %s: %w", s.path, err)
	}
	return s.closeFile()
}

func (s *parquetSource) openFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("store: open %s: %w", path, err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return fmt.Errorf("store: stat %s: %w", path, err)
	}
	opened, err := parquet.OpenFile(file, info.Size())
	if err != nil {
		file.Close()
		return fmt.Errorf("store: open %s: %w", path, err)
	}
	s.path, s.file, s.schema = path, file, opened.Schema()
	s.reader = parquet.NewReader(opened)
	s.columns = readColumns(s.schema)
	return nil
}

func (s *parquetSource) closeFile() error {
	if s.reader == nil {
		return nil
	}
	readErr := s.reader.Close()
	closeErr := s.file.Close()
	s.reader, s.file = nil, nil
	if err := errors.Join(readErr, closeErr); err != nil {
		return fmt.Errorf("store: close %s: %w", s.path, err)
	}
	return nil
}

func (s *parquetSource) close() error {
	s.paths = nil
	return s.closeFile()
}

func (s *parquetSource) encode(row parquet.Row) ([]byte, error) {
	encoded := []byte{'{'}
	for _, value := range row {
		column := s.columns[value.Column()]
		if s.only != nil && !s.only[column.name] {
			continue
		}
		if len(encoded) > 1 {
			encoded = append(encoded, ',')
		}
		encoded = append(append(encoded, column.key...), ':')
		var err error
		if encoded, err = appendValue(encoded, column, value); err != nil {
			return nil, fmt.Errorf("store: encode %s.%s: %w", s.path, column.name, err)
		}
	}
	return append(encoded, '}'), nil
}

func appendValue(encoded []byte, column readColumn, value parquet.Value) ([]byte, error) {
	if value.IsNull() {
		return append(encoded, "null"...), nil
	}
	switch column.kind {
	case Boolean:
		return strconv.AppendBool(encoded, value.Boolean()), nil
	case Integer:
		return strconv.AppendInt(encoded, value.Int64(), 10), nil
	case JSON:
		return append(encoded, value.ByteArray()...), nil
	}
	marshalled, err := json.Marshal(scalar(column, value))
	if err != nil {
		return nil, err
	}
	return append(encoded, marshalled...), nil
}

func scalar(column readColumn, value parquet.Value) any {
	switch column.kind {
	case Float:
		return value.Double()
	case Timestamp:
		return moment(value.Int64(), column.scale)
	}
	return string(value.ByteArray())
}

func moment(value int64, scale time.Duration) time.Time {
	switch scale {
	case time.Millisecond:
		return time.UnixMilli(value).UTC()
	case time.Nanosecond:
		return time.Unix(0, value).UTC()
	}
	return time.UnixMicro(value).UTC()
}
