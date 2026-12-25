package archive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simonbalfe/pagelode/internal/audit"
)

func UploadAudit(ctx context.Context, objects Objects, run string) (string, error) {
	saved, err := audit.Prepare(run)
	defer saved.Remove()
	if err != nil {
		return "", err
	}
	prefix := auditPrefix + saved.RunID + "/"
	for _, part := range saved.Parts {
		if err := objects.PutFile(ctx, part.Key, part.Path); err != nil {
			return "", err
		}
	}
	sqlKeys := make([]string, 0, len(saved.SQLFiles))
	for _, path := range saved.SQLFiles {
		key := prefix + "sql/" + filepath.Base(path)
		if err := objects.PutFile(ctx, key, path); err != nil {
			return "", err
		}
		sqlKeys = append(sqlKeys, key)
	}
	if err := putMarker(ctx, objects, prefix+uploadedMarker, map[string]any{"sql": sqlKeys}); err != nil {
		return "", err
	}
	return saved.RunID, os.WriteFile(filepath.Join(run, localMarker), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
}

func LoadAudit(ctx context.Context, objects Objects, db Database, id string) error {
	prefix := auditPrefix + id + "/"
	var existing int
	err := db.QueryRow(ctx, "SELECT count(*) FROM runs WHERE run_id = $1", id).Scan(&existing)
	if err != nil {
		return fmt.Errorf("archive: check run %s: %w", id, err)
	}
	if existing == 0 {
		raw, err := objects.GetBytes(ctx, prefix+uploadedMarker)
		if err != nil {
			return err
		}
		var marker struct {
			SQL []string `json:"sql"`
		}
		if err := json.Unmarshal(raw, &marker); err != nil {
			return fmt.Errorf("archive: decode %s: %w", prefix+uploadedMarker, err)
		}
		for _, key := range marker.SQL {
			statements, err := objects.GetBytes(ctx, key)
			if err != nil {
				return err
			}
			if err := execInTransaction(ctx, db, string(statements)); err != nil {
				return fmt.Errorf("archive: load %s: %w", key, err)
			}
		}
	}
	return putMarker(ctx, objects, prefix+loadedMarker, map[string]any{})
}

func execInTransaction(ctx context.Context, db Database, statements string) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, statements, pgx.QueryExecModeSimpleProtocol); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func LoadPending(ctx context.Context, objects Objects, db Database) error {
	var errs []error
	for _, kind := range []struct {
		prefix string
		load   func(context.Context, Objects, Database, string) error
	}{{batchPrefix, LoadBatch}, {auditPrefix, LoadAudit}} {
		keys, err := objects.List(ctx, kind.prefix)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, id := range pending(keys, kind.prefix) {
			if err := kind.load(ctx, objects, db, id); err != nil {
				errs = append(errs, err)
				continue
			}
			slog.Info("archive_loaded", "prefix", kind.prefix, "id", id)
		}
	}
	return errors.Join(errs...)
}

func pending(keys []string, prefix string) []string {
	uploaded, loaded := map[string]bool{}, map[string]bool{}
	var order []string
	for _, key := range keys {
		id, name, ok := strings.Cut(strings.TrimPrefix(key, prefix), "/")
		if !ok {
			continue
		}
		switch name {
		case uploadedMarker:
			uploaded[id] = true
			order = append(order, id)
		case loadedMarker:
			loaded[id] = true
		}
	}
	var ids []string
	for _, id := range order {
		if uploaded[id] && !loaded[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

func SettleBatches(ctx context.Context, objects Objects, db Database, directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("archive: read %s: %w", directory, err)
	}
	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if err := settleBatch(ctx, objects, db, filepath.Join(directory, entry.Name())); err != nil {
			errs = append(errs, fmt.Errorf("batch %s: %w", entry.Name(), err))
		}
	}
	return errors.Join(errs...)
}

func settleBatch(ctx context.Context, objects Objects, db Database, path string) error {
	record, err := readBatch(path)
	if err != nil || record.Status != "done" || record.ID != filepath.Base(path) {
		return nil
	}
	if _, err := os.Stat(filepath.Join(path, localMarker)); errors.Is(err, os.ErrNotExist) {
		if err := UploadBatch(ctx, objects, path); err != nil {
			return err
		}
		slog.Info("archive_uploaded", "batch", record.ID)
	}
	return settle(ctx, objects, db, path, batchPrefix+record.ID+"/", func() error { return LoadBatch(ctx, objects, db, record.ID) }, true)
}

func SettleAudit(ctx context.Context, objects Objects, db Database, run string, keep bool) error {
	id, err := UploadAudit(ctx, objects, run)
	if err != nil {
		return err
	}
	if keep {
		if err := os.WriteFile(filepath.Join(run, keepMarker), nil, 0o644); err != nil {
			return err
		}
	}
	slog.Info("archive_uploaded", "audit", id)
	return settle(ctx, objects, db, run, auditPrefix+id+"/", func() error { return LoadAudit(ctx, objects, db, id) }, !keep)
}

func SweepAudits(ctx context.Context, objects Objects, directory string) error {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		if _, err := os.Stat(filepath.Join(path, localMarker)); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(path, keepMarker)); err == nil {
			continue
		}
		if err := settle(ctx, objects, nil, path, auditPrefix+entry.Name()+"/", nil, true); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func settle(ctx context.Context, objects Objects, db Database, path string, prefix string, load func() error, remove bool) error {
	loaded, err := objects.Exists(ctx, prefix+loadedMarker)
	if err != nil {
		return err
	}
	if !loaded && db != nil && load != nil {
		if err := load(); err != nil {
			return err
		}
		loaded = true
	}
	if !loaded || !remove {
		return nil
	}
	trash := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".removing")
	if err := os.Rename(path, trash); err != nil {
		return fmt.Errorf("archive: clean up %s: %w", path, err)
	}
	slog.Info("archive_cleaned", "path", path)
	return os.RemoveAll(trash)
}
