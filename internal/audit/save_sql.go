package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	sqlChunkBytes    = 2_000_000
	sqlRowsPerInsert = 500
)

type sqlWriter struct {
	chunks []*strings.Builder
	head   string
	rows   []string
}

func (w *sqlWriter) statement(text string, newChunk bool) {
	if len(w.chunks) == 0 || newChunk || w.chunks[len(w.chunks)-1].Len() > sqlChunkBytes {
		w.chunks = append(w.chunks, &strings.Builder{})
	}
	w.chunks[len(w.chunks)-1].WriteString(text)
}

func (w *sqlWriter) insert(table string, columns string, values ...string) {
	head := fmt.Sprintf("INSERT INTO %s (%s) VALUES", table, columns)
	if head != w.head || len(w.rows) == sqlRowsPerInsert {
		w.flush()
		w.head = head
	}
	w.rows = append(w.rows, "("+strings.Join(values, ", ")+")")
}

func (w *sqlWriter) flush() {
	if len(w.rows) == 0 {
		return
	}
	w.statement(w.head+"\n"+strings.Join(w.rows, ",\n")+"\nON CONFLICT DO NOTHING;\n", false)
	w.rows = nil
}

func (w *sqlWriter) insertLast(table string, columns string, values ...string) {
	w.flush()
	w.statement(fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING;\n", table, columns, strings.Join(values, ", ")), true)
}

func (s *savedRun) writeSQL(run string, base string) error {
	writer := &sqlWriter{}
	s.writeFiles(writer)
	s.writeParts(writer)
	if err := s.writePages(writer, run); err != nil {
		return err
	}
	s.writeJudgments(writer)
	s.writeResults(writer)
	s.writeScorecards(writer)
	s.writeRun(writer)
	for index, chunk := range writer.chunks {
		path := fmt.Sprintf("%s.%03d", base, index)
		if err := os.WriteFile(path, []byte(chunk.String()), 0o644); err != nil {
			return fmt.Errorf("audit: save sql: %w", err)
		}
		s.sqlFiles = append(s.sqlFiles, path)
	}
	return nil
}

func (s *savedRun) writeRun(w *sqlWriter) {
	w.insertLast("runs", "run_id, created_at, saved_at, detector_version, git_commit, git_dirty, seed, random_sites, flagged_sites, state_sites, models, definition_versions, judge_system, sites, cost_usd, archive_key, archive_sha256, archive_bytes",
		sqlText(s.id), sqlText(s.plan.CreatedAt.UTC().Format(time.RFC3339)), sqlText(s.savedAt.Format(time.RFC3339)), sqlText(s.plan.DetectorVersion),
		sqlOptional(s.plan.GitCommit), sqlBool(s.plan.GitDirty), strconv.FormatInt(s.plan.Seed, 10), strconv.Itoa(s.plan.Random), strconv.Itoa(s.plan.Flagged), strconv.Itoa(s.plan.State),
		sqlJSON(s.plan.Models), sqlJSON(s.plan.Versions), sqlJSONOptional(s.plan.JudgeSystem), strconv.Itoa(s.card.Sites), strconv.FormatFloat(s.card.CostUSD, 'f', -1, 64),
		sqlText(s.archiveKey), sqlText(s.archiveSHA256), strconv.FormatInt(s.archiveBytes, 10))
}

func (s *savedRun) writeFiles(w *sqlWriter) {
	for _, item := range s.files {
		w.insert("run_files", "run_id, path, sha256, bytes", sqlText(s.id), sqlText(item.path), sqlText(item.sha256), strconv.FormatInt(item.bytes, 10))
	}
}

func (s *savedRun) writeParts(w *sqlWriter) {
	for index, part := range s.parts {
		w.insert("run_archive_parts", "run_id, part, object_key, sha256, bytes", sqlText(s.id), strconv.Itoa(index), sqlText(part.key), sqlText(part.sha256), strconv.FormatInt(part.bytes, 10))
	}
}

func (s *savedRun) writePages(w *sqlWriter, run string) error {
	return store.ScanTable(filepath.Join(run, corpusCrawl), store.PagesFile, func(line []byte) error {
		var page model.Page
		if err := json.Unmarshal(line, &page); err != nil {
			return fmt.Errorf("audit: page row: %w", err)
		}
		w.insert("run_pages", "run_id, page_id, company_id, url, page_type, http_status, content_hash, html_path",
			sqlText(s.id), sqlText(page.PageID), sqlText(page.CompanyID), sqlOptional(page.FinalURL), sqlOptional(page.PageType),
			strconv.Itoa(page.HTTPStatus), sqlOptional(page.ContentHash), sqlOptional(joinPath(corpusCrawl, page.HTMLPath)))
		return nil
	})
}

func (s *savedRun) writeJudgments(w *sqlWriter) {
	for _, call := range s.judgments {
		w.insert("judge_calls", "run_id, company_id, route, model, cost, error, prompt_sha256, answers, at",
			sqlText(s.id), sqlText(call.CompanyID), sqlText(call.Route), sqlText(call.Model), strconv.FormatFloat(call.Cost, 'f', -1, 64),
			sqlOptional(oneLine(call.Error)), sqlOptional(call.Prompt), sqlJSON(call.Answers), sqlText(call.At.UTC().Format(time.RFC3339)))
	}
}

func (s *savedRun) writeResults(w *sqlWriter) {
	for _, result := range s.results {
		w.insert("results", "run_id, company_id, website, attribute, route, random, detector, rules, judges, decision_status, decision_source, gold, disputed, outcomes, tp, fp, fn, tn",
			sqlText(s.id), sqlText(result.CompanyID), sqlText(result.Website), sqlText(result.Attribute), sqlText(result.Route), sqlBool(result.Random),
			sqlJSON(result.Detector), sqlJSON(result.Rules), sqlJSON(result.Judges), sqlText(result.Decision.Status), sqlText(result.Decision.Source),
			sqlJSON(result.Decision.Gold), sqlJSON(result.Decision.Disputed), sqlJSON(result.Outcomes),
			strconv.Itoa(result.Tally.TP), strconv.Itoa(result.Tally.FP), strconv.Itoa(result.Tally.FN), strconv.Itoa(result.Tally.TN))
	}
}

func (s *savedRun) writeScorecards(w *sqlWriter) {
	for _, score := range s.card.Signals {
		precision, recall := sqlInterval(score.Precision), sqlInterval(score.Recall)
		w.insert("scorecards", "run_id, attribute, route, health, precision, precision_low, precision_high, precision_n, recall, recall_low, recall_high, recall_n, tp, fp, fn, tn, outcomes",
			append(append([]string{sqlText(s.id), sqlText(score.Attribute), sqlText(score.Route), sqlText(score.Health)}, append(precision, recall...)...),
				strconv.Itoa(score.Tally.TP), strconv.Itoa(score.Tally.FP), strconv.Itoa(score.Tally.FN), strconv.Itoa(score.Tally.TN),
				sqlJSON(score.Outcomes))...)
	}
	for _, rule := range s.card.Rules {
		w.insert("rule_scores", "run_id, attribute, rule, tp, fp", sqlText(s.id), sqlText(rule.Attribute), sqlText(rule.Rule), strconv.Itoa(rule.TP), strconv.Itoa(rule.FP))
	}
}

func sqlText(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func sqlOptional(value string) string {
	if value == "" {
		return "NULL"
	}
	return sqlText(value)
}

func sqlBool(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func sqlJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "NULL"
	}
	return sqlText(string(raw))
}

func sqlJSONOptional(value string) string {
	if value == "" {
		return "NULL"
	}
	return sqlJSON(value)
}

func sqlInterval(interval *Interval) []string {
	if interval == nil {
		return []string{"NULL", "NULL", "NULL", "NULL"}
	}
	format := func(number float64) string { return strconv.FormatFloat(number, 'f', -1, 64) }
	return []string{format(interval.Value), format(interval.Low), format(interval.High), strconv.Itoa(interval.N)}
}

func oneLine(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func joinPath(directory string, name string) string {
	if name == "" {
		return ""
	}
	return directory + "/" + name
}
