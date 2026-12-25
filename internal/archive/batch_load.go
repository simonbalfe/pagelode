package archive

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/klauspost/compress/zstd"

	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

type Database interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var batchColumns = []string{"batch_id", "status", "sites", "llm", "created_at", "started_at", "finished_at", "r2_prefix", "saved_at", "page_type_counts"}
var siteColumns = []string{"batch_id", "company_id", "website", "crawl_status", "is_live", "http_status", "final_domain", "pages_crawled", "data"}
var valueColumns = []string{"batch_id", "company_id", "signal", "value", "confidence", "method", "null_reason", "evidence", "detector_version"}

type batchRows struct {
	batch  []any
	sites  [][]any
	values [][]any
}

func LoadBatch(ctx context.Context, objects Objects, db Database, id string) error {
	prefix := batchPrefix + id + "/"
	raw, err := objects.GetBytes(ctx, prefix+batchFile)
	if err != nil {
		return err
	}
	var record batchRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return fmt.Errorf("archive: decode %s: %w", prefix+batchFile, err)
	}
	work, err := os.MkdirTemp("", "archive-load-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	for _, name := range detectTables {
		if err := objects.GetFile(ctx, prefix+"detect/"+name+".zst", filepath.Join(work, name+".zst")); err != nil {
			return err
		}
	}
	rows, err := buildBatchRows(record, work)
	if err != nil {
		return err
	}
	if err := writeBatchRows(ctx, db, id, rows); err != nil {
		return err
	}
	return putMarker(ctx, objects, prefix+loadedMarker, map[string]any{"sites": len(rows.sites), "values": len(rows.values)})
}

func buildBatchRows(record batchRecord, work string) (batchRows, error) {
	counts, err := json.Marshal(record.PageTypeCounts)
	if err != nil {
		return batchRows{}, err
	}
	if record.PageTypeCounts == nil {
		counts = []byte("{}")
	}
	rows := batchRows{batch: []any{record.ID, record.Status, record.Sites, boolInt(record.LLM), optional(record.CreatedAt), optional(record.StartedAt), optional(record.FinishedAt), batchPrefix + record.ID, time.Now().UTC().Format(time.RFC3339), string(counts)}}
	sites := map[string][]any{}
	err = eachLine(filepath.Join(work, store.SitesFile+".zst"), func(line []byte) error {
		var site struct {
			CompanyID    string `json:"company_id"`
			Website      string `json:"website"`
			CrawlStatus  string `json:"crawl_status"`
			IsLive       bool   `json:"is_live"`
			HTTPStatus   *int   `json:"http_status"`
			FinalDomain  string `json:"final_domain"`
			PagesCrawled *int   `json:"pages_crawled"`
		}
		if err := json.Unmarshal(line, &site); err != nil || site.CompanyID == "" {
			return err
		}
		sites[site.CompanyID] = []any{record.ID, site.CompanyID, optional(site.Website), optional(site.CrawlStatus), boolInt(site.IsLive), site.HTTPStatus, optional(site.FinalDomain), site.PagesCrawled, string(line)}
		return nil
	})
	if err != nil {
		return rows, err
	}
	rows.sites = sortedRows(sites)
	evidence, err := readEvidence(filepath.Join(work, store.EvidenceFile+".zst"))
	if err != nil {
		return rows, err
	}
	values := map[string][]any{}
	err = eachLine(filepath.Join(work, store.AttributesFile+".zst"), func(line []byte) error {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(line, &fields); err != nil {
			return err
		}
		var companyID, version string
		json.Unmarshal(fields["company_id"], &companyID)
		json.Unmarshal(fields["detector_version"], &version)
		if companyID == "" {
			return nil
		}
		for signal, value := range fields {
			if signal == "company_id" || signal == "crawl_id" || signal == "detector_version" {
				continue
			}
			found := evidence[companyID+"\x00"+signal]
			values[companyID+"\x00"+signal] = []any{record.ID, companyID, signal, jsonText(value), found.confidence, found.method, found.nullReason, found.proofs, optional(version)}
		}
		return nil
	})
	rows.values = sortedRows(values)
	return rows, err
}

type evidenceRow struct {
	confidence any
	method     any
	nullReason any
	proofs     any
}

func readEvidence(path string) (map[string]evidenceRow, error) {
	found := map[string]evidenceRow{}
	err := eachLine(path, func(line []byte) error {
		var row struct {
			CompanyID  string          `json:"company_id"`
			Attribute  string          `json:"attribute"`
			Confidence *string         `json:"confidence"`
			Method     *string         `json:"method"`
			NullReason *string         `json:"null_reason"`
			Evidence   json.RawMessage `json:"evidence"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		found[row.CompanyID+"\x00"+row.Attribute] = evidenceRow{present(row.Confidence), present(row.Method), present(row.NullReason), jsonText(row.Evidence)}
		return nil
	})
	return found, err
}

func writeBatchRows(ctx context.Context, db Database, id string, rows batchRows) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("archive: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	for _, table := range []string{"signal_values", "sites", "batches"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE batch_id = $1", id); err != nil {
			return fmt.Errorf("archive: clear %s: %w", table, err)
		}
	}
	copies := []struct {
		table   string
		columns []string
		rows    [][]any
	}{
		{"batches", batchColumns, [][]any{rows.batch}},
		{"sites", siteColumns, rows.sites},
		{"signal_values", valueColumns, rows.values},
	}
	for _, copy := range copies {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{copy.table}, copy.columns, pgx.CopyFromRows(copy.rows)); err != nil {
			return fmt.Errorf("archive: copy %s: %w", copy.table, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("archive: commit: %w", err)
	}
	return nil
}

func eachLine(path string, visit func(line []byte) error) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	decoder, err := zstd.NewReader(file)
	if err != nil {
		return err
	}
	defer decoder.Close()
	scanner := bufio.NewScanner(decoder)
	scanner.Buffer(make([]byte, 1<<20), 256<<20)
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		if len(line) == 0 {
			continue
		}
		if err := visit(line); err != nil {
			return fmt.Errorf("archive: read %s: %w", filepath.Base(path), err)
		}
	}
	return scanner.Err()
}

func sortedRows(byKey map[string][]any) [][]any {
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	rows := make([][]any, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, byKey[key])
	}
	return rows
}

func jsonText(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return string(raw)
}

func optional(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func present(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
