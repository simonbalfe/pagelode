package store

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/simonbalfe/pagelode/internal/model"
)

type Kind int

const (
	Text Kind = iota
	Integer
	Float
	Boolean
	Timestamp
	JSON
)

type Column struct {
	Name string
	Kind Kind
}

func columnsFor(name string, attributes []Column) ([]Column, error) {
	switch name {
	case SitesFile:
		return columnsOf(reflect.TypeFor[model.Site]()), nil
	case PagesFile:
		return columnsOf(reflect.TypeFor[model.Page]()), nil
	case LinksFile:
		return columnsOf(reflect.TypeFor[model.Link]()), nil
	case KnownFilesFile:
		return columnsOf(reflect.TypeFor[KnownFiles]()), nil
	case EvidenceFile:
		return columnsOf(reflect.TypeFor[model.Evidence]()), nil
	case AttributesFile:
		if len(attributes) == 0 {
			return nil, fmt.Errorf("store: %s needs attribute columns for parquet", tableName(name))
		}
		return attributes, nil
	}
	return nil, fmt.Errorf("store: no parquet schema for %s", name)
}

func columnsOf(structure reflect.Type) []Column {
	var columns []Column
	for index := range structure.NumField() {
		field := structure.Field(index)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if !field.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		columns = append(columns, Column{Name: name, Kind: kindOf(field.Type)})
	}
	return columns
}

func kindOf(typ reflect.Type) Kind {
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ == reflect.TypeFor[time.Time]() {
		return Timestamp
	}
	switch typ.Kind() {
	case reflect.String:
		return Text
	case reflect.Bool:
		return Boolean
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Integer
	case reflect.Float32, reflect.Float64:
		return Float
	}
	return JSON
}

func node(kind Kind) parquet.Node {
	switch kind {
	case Integer:
		return parquet.Int(64)
	case Float:
		return parquet.Leaf(parquet.DoubleType)
	case Boolean:
		return parquet.Leaf(parquet.BooleanType)
	case Timestamp:
		return parquet.Timestamp(parquet.Microsecond)
	case JSON:
		return parquet.JSON()
	}
	return parquet.String()
}
