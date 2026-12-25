package store

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/parquet-go/parquet-go"
)

const (
	partPrefix   = "part-"
	partSuffix   = ".parquet"
	rowGroupRows = 64 * 1024
)

func tableName(name string) string {
	return strings.TrimSuffix(name, ".jsonl")
}

func partName(index int) string {
	return fmt.Sprintf("%s%05d%s", partPrefix, index, partSuffix)
}

func parts(directory string) ([]string, error) {
	if _, err := os.Stat(directory); err != nil {
		return nil, fmt.Errorf("store: open %s: %w", directory, err)
	}
	paths, err := filepath.Glob(filepath.Join(directory, partPrefix+"*"+partSuffix))
	if err != nil {
		return nil, fmt.Errorf("store: list %s: %w", directory, err)
	}
	sort.Strings(paths)
	return paths, nil
}

func partIndex(path string) int {
	index, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), partPrefix), partSuffix))
	if err != nil {
		return 0
	}
	return index
}

func lastPart(directory string) (int, error) {
	existing, err := parts(directory)
	if err != nil {
		return 0, err
	}
	last := 0
	for _, path := range existing {
		last = max(last, partIndex(path))
	}
	return last, nil
}

func newParquetWriter(output io.Writer, schema *parquet.Schema) *parquet.Writer {
	return parquet.NewWriter(output, schema, parquet.Compression(&parquet.Zstd), parquet.MaxRowsPerRowGroup(rowGroupRows))
}
