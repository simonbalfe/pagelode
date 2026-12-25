package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/parquet-go/parquet-go"
)

type table struct {
	name    string
	schema  *parquet.Schema
	columns []Column
	index   map[string]int
	file    *os.File
	writer  *parquet.Writer
}

func newTable(name string, columns []Column) *table {
	group := parquet.Group{}
	kinds := map[string]Kind{}
	for _, column := range columns {
		group[column.Name] = parquet.Optional(node(column.Kind))
		kinds[column.Name] = column.Kind
	}
	schema := parquet.NewSchema(tableName(name), group)
	t := &table{name: tableName(name), schema: schema, index: map[string]int{}}
	for index, field := range schema.Fields() {
		t.columns = append(t.columns, Column{Name: field.Name(), Kind: kinds[field.Name()]})
		t.index[field.Name()] = index
	}
	return t
}

func (t *table) write(directory string, part int, encoded []byte) error {
	row, err := t.row(encoded)
	if err != nil {
		return err
	}
	return t.writeRows(directory, part, []parquet.Row{row})
}

func (t *table) writeRows(directory string, part int, rows []parquet.Row) error {
	if err := t.open(directory, part); err != nil {
		return err
	}
	if _, err := t.writer.WriteRows(rows); err != nil {
		return fmt.Errorf("store: write %s: %w", t.name, err)
	}
	return nil
}

func (t *table) row(encoded []byte) (parquet.Row, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &object); err != nil {
		return nil, fmt.Errorf("store: encode %s: %w", t.name, err)
	}
	for key := range object {
		if _, ok := t.index[key]; !ok {
			return nil, fmt.Errorf("store: %s has no column %q", t.name, key)
		}
	}
	row := make(parquet.Row, len(t.columns))
	for index, column := range t.columns {
		raw, ok := object[column.Name]
		if !ok || string(raw) == "null" {
			row[index] = parquet.Value{}.Level(0, 0, index)
			continue
		}
		value, err := encodeValue(column.Kind, raw)
		if err != nil {
			return nil, fmt.Errorf("store: %s.%s: %w", t.name, column.Name, err)
		}
		row[index] = value.Level(0, 1, index)
	}
	return row, nil
}

func (t *table) open(directory string, part int) error {
	if t.writer != nil {
		return nil
	}
	path := filepath.Join(directory, t.name, partName(part)) + ".tmp"
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("store: create %s: %w", path, err)
	}
	t.file = file
	t.writer = newParquetWriter(file, t.schema)
	return nil
}

func (t *table) finish(directory string, part int) error {
	if t.writer == nil {
		return nil
	}
	writeErr := t.writer.Close()
	closeErr := t.file.Close()
	t.writer, t.file = nil, nil
	final := filepath.Join(directory, t.name, partName(part))
	if err := errors.Join(writeErr, closeErr); err != nil {
		os.Remove(final + ".tmp")
		return fmt.Errorf("store: close %s: %w", final, err)
	}
	return promote(final)
}

func encodeValue(kind Kind, raw json.RawMessage) (parquet.Value, error) {
	switch kind {
	case Integer:
		return encodeInteger(raw)
	case Float:
		float, err := strconv.ParseFloat(string(raw), 64)
		if err != nil {
			return parquet.Value{}, fmt.Errorf("not a number: %s", raw)
		}
		return parquet.DoubleValue(float), nil
	case Boolean:
		var flag bool
		if err := json.Unmarshal(raw, &flag); err != nil {
			return parquet.Value{}, fmt.Errorf("not a boolean: %s", raw)
		}
		return parquet.BooleanValue(flag), nil
	case Timestamp:
		var moment time.Time
		if err := json.Unmarshal(raw, &moment); err != nil {
			return parquet.Value{}, fmt.Errorf("not a timestamp: %s", raw)
		}
		return parquet.Int64Value(moment.UnixMicro()), nil
	case JSON:
		return parquet.ByteArrayValue(raw), nil
	}
	return encodeText(raw), nil
}

func encodeInteger(raw json.RawMessage) (parquet.Value, error) {
	number := string(raw)
	if integer, err := strconv.ParseInt(number, 10, 64); err == nil {
		return parquet.Int64Value(integer), nil
	}
	float, err := strconv.ParseFloat(number, 64)
	if err != nil || float != float64(int64(float)) {
		return parquet.Value{}, fmt.Errorf("not an integer: %s", raw)
	}
	return parquet.Int64Value(int64(float)), nil
}

func encodeText(raw json.RawMessage) parquet.Value {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return parquet.ByteArrayValue(raw)
	}
	return parquet.ByteArrayValue([]byte(text))
}
