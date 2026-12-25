package archive

import (
	"archive/tar"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

const (
	batchPrefix    = "batches/"
	auditPrefix    = "audits/"
	uploadedMarker = "_uploaded.json"
	loadedMarker   = "_loaded.json"
	localMarker    = ".uploaded"
	keepMarker     = ".keep"
	batchFile      = "batch.json"
	htmlPartBytes  = 250 << 20
	workDir        = ".archive"
)

var detectTables = []string{store.SitesFile, store.AttributesFile, store.EvidenceFile}

type batchRecord struct {
	ID             string         `json:"id"`
	Status         string         `json:"status"`
	Sites          int            `json:"sites"`
	LLM            bool           `json:"llm"`
	CreatedAt      string         `json:"created_at,omitempty"`
	StartedAt      string         `json:"started_at,omitempty"`
	FinishedAt     string         `json:"finished_at,omitempty"`
	PageTypeCounts map[string]int `json:"page_type_counts,omitempty"`
}

func readBatch(directory string) (batchRecord, error) {
	var record batchRecord
	raw, err := os.ReadFile(filepath.Join(directory, batchFile))
	if err != nil {
		return record, fmt.Errorf("archive: read batch: %w", err)
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		return record, fmt.Errorf("archive: decode batch: %w", err)
	}
	return record, nil
}

func UploadBatch(ctx context.Context, objects Objects, directory string) error {
	record, err := readBatch(directory)
	if err != nil {
		return err
	}
	if record.Status != "done" {
		return fmt.Errorf("archive: batch %s is %s, not done", record.ID, record.Status)
	}
	prefix := batchPrefix + record.ID + "/"
	if err := RemovePrefix(ctx, objects, prefix); err != nil {
		return err
	}
	work := filepath.Join(directory, workDir)
	if err := os.RemoveAll(work); err != nil {
		return fmt.Errorf("archive: clear %s: %w", work, err)
	}
	defer os.RemoveAll(work)
	crawl := filepath.Join(directory, "crawl")
	if err := UploadCrawl(ctx, objects, crawl, work, prefix); err != nil {
		return err
	}
	if err := uploadCompressed(ctx, objects, filepath.Join(directory, "detect"), detectTables, work, prefix+"detect/"); err != nil {
		return err
	}
	if err := uploadCompressed(ctx, objects, crawl, []string{store.SitesFile}, filepath.Join(work, "crawl"), prefix+"crawl/"); err != nil {
		return err
	}
	record.PageTypeCounts, err = pageTypeCounts(filepath.Join(crawl, store.PagesFile))
	if err != nil {
		return err
	}
	summary, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := objects.PutBytes(ctx, prefix+batchFile, summary); err != nil {
		return err
	}
	if err := putMarker(ctx, objects, prefix+uploadedMarker, map[string]any{}); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, localMarker), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
}

func UploadCrawl(ctx context.Context, objects Objects, crawl string, work string, prefix string) error {
	return together(ctx,
		func(ctx context.Context) error {
			return uploadTables(ctx, objects, crawl, filepath.Join(work, "parquet"), prefix)
		},
		func(ctx context.Context) error {
			return uploadHTML(ctx, objects, store.HTMLDir(crawl), filepath.Join(work, "html"), prefix+"html/html.tar.part-")
		},
	)
}

func RemovePrefix(ctx context.Context, objects Objects, prefix string) error {
	keys, err := objects.List(ctx, prefix)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := objects.Remove(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

func putMarker(ctx context.Context, objects Objects, key string, fields map[string]any) error {
	fields["at"] = time.Now().UTC().Format(time.RFC3339)
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return objects.PutBytes(ctx, key, raw)
}

func uploadTables(ctx context.Context, objects Objects, crawl string, out string, prefix string) error {
	if _, err := os.Stat(filepath.Join(crawl, store.SitesFile)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := store.ConvertTables(crawl, out, store.Parquet, nil); err != nil {
		return fmt.Errorf("archive: convert crawl tables: %w", err)
	}
	uploads := newUploads(ctx, objects)
	walkErr := filepath.WalkDir(out, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(out, path)
		if err != nil {
			return err
		}
		return uploads.put(prefix+filepath.ToSlash(relative), path, false)
	})
	return errors.Join(walkErr, uploads.wait())
}

func uploadCompressed(ctx context.Context, objects Objects, directory string, names []string, work string, prefix string) error {
	for _, name := range names {
		source := filepath.Join(directory, name)
		if _, err := os.Stat(source); errors.Is(err, os.ErrNotExist) {
			continue
		}
		target := filepath.Join(work, name+".zst")
		if err := compressFile(source, target); err != nil {
			return err
		}
		if err := objects.PutFile(ctx, prefix+name+".zst", target); err != nil {
			return err
		}
	}
	return nil
}

func compressFile(source string, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("archive: open %s: %w", source, err)
	}
	defer input.Close()
	output, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("archive: create %s: %w", target, err)
	}
	encoder, err := zstd.NewWriter(output)
	if err != nil {
		output.Close()
		return err
	}
	_, copyErr := io.Copy(encoder, input)
	if err := errors.Join(copyErr, encoder.Close(), output.Close()); err != nil {
		return fmt.Errorf("archive: compress %s: %w", source, err)
	}
	return nil
}

func pageTypeCounts(path string) (map[string]int, error) {
	counts := map[string]int{}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return counts, nil
	}
	if err != nil {
		return nil, fmt.Errorf("archive: open %s: %w", path, err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 64<<20)
	for scanner.Scan() {
		var row struct {
			PageType string `json:"page_type"`
		}
		if json.Unmarshal(scanner.Bytes(), &row) == nil && row.PageType != "" {
			counts[row.PageType]++
		}
	}
	return counts, scanner.Err()
}

func uploadHTML(ctx context.Context, objects Objects, root string, work string, keyPrefix string) error {
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	parts := &partWriter{uploads: newUploads(ctx, objects), work: work, keyPrefix: keyPrefix}
	packed := tar.NewWriter(parts)
	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		relative, err := filepath.Rel(filepath.Dir(root), path)
		if err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relative)
		if err := packed.WriteHeader(header); err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(packed, file)
		return errors.Join(copyErr, file.Close())
	})
	if err := errors.Join(walkErr, packed.Close()); err != nil {
		return fmt.Errorf("archive: pack html: %w", errors.Join(err, parts.discard()))
	}
	return parts.finish()
}

type partWriter struct {
	uploads   *uploads
	work      string
	keyPrefix string
	index     int
	file      *os.File
	written   int64
}

func (p *partWriter) Write(data []byte) (int, error) {
	total := 0
	for len(data) > 0 {
		if p.file == nil {
			file, err := os.Create(filepath.Join(p.work, fmt.Sprintf("part-%03d", p.index)))
			if err != nil {
				return total, err
			}
			p.file, p.written = file, 0
		}
		room := htmlPartBytes - p.written
		chunk := data
		if int64(len(chunk)) > room {
			chunk = chunk[:room]
		}
		n, err := p.file.Write(chunk)
		total += n
		p.written += int64(n)
		data = data[n:]
		if err != nil {
			return total, err
		}
		if p.written == htmlPartBytes {
			if err := p.flush(); err != nil {
				return total, err
			}
		}
	}
	return total, nil
}

func (p *partWriter) flush() error {
	path := p.file.Name()
	if err := p.file.Close(); err != nil {
		return err
	}
	p.file = nil
	key := fmt.Sprintf("%s%03d", p.keyPrefix, p.index)
	p.index++
	return p.uploads.put(key, path, true)
}

func (p *partWriter) finish() error {
	var flushErr error
	if p.file != nil {
		flushErr = p.flush()
	}
	return errors.Join(flushErr, p.uploads.wait())
}

func (p *partWriter) discard() error {
	if p.file != nil {
		p.file.Close()
		os.Remove(p.file.Name())
		p.file = nil
	}
	return p.uploads.wait()
}
