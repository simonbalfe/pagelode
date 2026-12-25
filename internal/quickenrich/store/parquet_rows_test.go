package store

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLines(t *testing.T, directory string, name string, count int, line func(int) string) {
	t.Helper()
	file, err := os.Create(filepath.Join(directory, name))
	if err != nil {
		t.Fatal(err)
	}
	buffer := bufio.NewWriter(file)
	for index := range count {
		fmt.Fprintln(buffer, line(index))
	}
	if err := buffer.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestParallelConversionKeepsEveryRowInOrder(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	const count = 5*batchRows + 7
	writeLines(t, in, SitesFile, count, func(index int) string { return fmt.Sprintf(`{"company_id":"c%d"}`, index) })
	if err := ConvertTables(in, out, Parquet, nil); err != nil {
		t.Fatal(err)
	}
	index := 0
	err := scan(out, Parquet, SitesFile, func(line []byte) error {
		if want := fmt.Sprintf(`"company_id":"c%d"`, index); !strings.Contains(string(line), want) {
			return fmt.Errorf("row %d is %s", index, line)
		}
		index++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if index != count {
		t.Fatalf("got %d rows, want %d", index, count)
	}
}

func TestParallelConversionReportsABadRow(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	writeLines(t, in, SitesFile, 40*batchRows, func(index int) string {
		if index == 300 {
			return `{"no_such_column":1}`
		}
		return `{"company_id":"c"}`
	})
	if err := ConvertTables(in, out, Parquet, nil); err == nil {
		t.Fatal("a row with an unknown column must fail the conversion")
	}
}
