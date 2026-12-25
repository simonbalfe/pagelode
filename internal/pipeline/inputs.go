package pipeline

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"

	"github.com/simonbalfe/pagelode/internal/crawl"
)

func ReadInputs(path string) ([]crawl.Input, error) {
	records, err := readRecords(path)
	if err != nil {
		return nil, err
	}
	idColumn, websiteColumn := -1, 0
	if len(records) > 0 {
		idColumn, websiteColumn = headerColumns(records[0])
		if isHeaderRow(records[0], idColumn, websiteColumn) {
			records = records[1:]
		}
	}
	return InputsFromRecords(records, idColumn, websiteColumn), nil
}

func readRecords(path string) ([][]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open input: %w", err)
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}
	return records, nil
}

func isHeaderRow(header []string, idColumn int, websiteColumn int) bool {
	if idColumn >= 0 {
		return true
	}
	if websiteColumn >= len(header) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(header[websiteColumn])) {
	case "website", "domain", "url":
		return true
	default:
		return false
	}
}

func headerColumns(header []string) (int, int) {
	idColumn, websiteColumn := -1, 0
	for index, name := range header {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "company_id", "id":
			idColumn = index
		case "website", "domain", "url":
			websiteColumn = index
		}
	}
	return idColumn, websiteColumn
}

func InputsFromRecords(records [][]string, idColumn int, websiteColumn int) []crawl.Input {
	inputs := make([]crawl.Input, 0, len(records))
	seen := map[string]bool{}
	for _, record := range records {
		input, ok := recordInput(record, idColumn, websiteColumn)
		if !ok || seen[input.CompanyID] {
			continue
		}
		seen[input.CompanyID] = true
		inputs = append(inputs, input)
	}
	return inputs
}

func recordInput(record []string, idColumn int, websiteColumn int) (crawl.Input, bool) {
	if websiteColumn >= len(record) {
		return crawl.Input{}, false
	}
	website := strings.TrimSpace(record[websiteColumn])
	if website == "" || strings.HasPrefix(website, "#") {
		return crawl.Input{}, false
	}
	id := website
	if idColumn >= 0 && idColumn < len(record) && strings.TrimSpace(record[idColumn]) != "" {
		id = strings.TrimSpace(record[idColumn])
	}
	return crawl.Input{CompanyID: id, Website: website}, true
}
