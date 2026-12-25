package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/klauspost/compress/zstd"
	"github.com/simonbalfe/pagelode/internal/model"
)

type KnownFiles struct {
	CompanyID string `json:"company_id"`
	CrawlID   string `json:"crawl_id"`
	Robots    string `json:"robots_txt,omitempty"`
	LLMs      string `json:"llms_txt,omitempty"`
	RSS       string `json:"rss,omitempty"`
}

type Options struct {
	Fresh      bool
	Format     Format
	Batch      int
	Attributes []Column
}

type Writer struct {
	directory string
	format    Format
	mutex     sync.Mutex
	files     map[string]*os.File
	buffers   map[string]*bufio.Writer
	tables    map[string]*table
	order     []string
	batch     int
	sites     int
	part      int
	encoder   *zstd.Encoder
}

func Create(directory string, options Options, names ...string) (*Writer, error) {
	format := orDefault(options.Format)
	if err := prepare(directory, format, options.Fresh, names); err != nil {
		return nil, err
	}
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return nil, fmt.Errorf("store: zstd: %w", err)
	}
	writer := &Writer{directory: directory, format: format, files: map[string]*os.File{}, buffers: map[string]*bufio.Writer{}, tables: map[string]*table{}, batch: options.Batch, encoder: encoder}
	if writer.batch <= 0 {
		writer.batch = DefaultBatch
	}
	open := writer.openFiles
	if format == Parquet {
		open = writer.openTables
	}
	if err := open(options, names); err != nil {
		writer.Close()
		return nil, err
	}
	return writer, nil
}

func prepare(directory string, format Format, fresh bool, names []string) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("store: create %s: %w", directory, err)
	}
	if !fresh {
		return conflict(directory, format, names)
	}
	for _, name := range names {
		if err := os.RemoveAll(location(directory, format.other(), name)); err != nil {
			return fmt.Errorf("store: remove %s: %w", name, err)
		}
	}
	return nil
}

func (w *Writer) openFiles(options Options, names []string) error {
	mode := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if options.Fresh {
		mode |= os.O_TRUNC
	}
	for _, name := range names {
		file, err := os.OpenFile(filepath.Join(w.directory, name), mode, 0o644)
		if err != nil {
			return fmt.Errorf("store: open %s: %w", name, err)
		}
		w.files[name] = file
		w.buffers[name] = bufio.NewWriterSize(file, 1<<20)
	}
	return nil
}

func (w *Writer) WriteCrawl(site model.Site, pages []model.Page, links []model.Link, known KnownFiles) error {
	for i := range pages {
		path, err := w.writeHTML(site, pages[i])
		if err != nil {
			return err
		}
		pages[i].HTMLPath = path
	}
	w.mutex.Lock()
	defer w.mutex.Unlock()
	if err := w.append(SitesFile, site); err != nil {
		return err
	}
	if err := appendEach(w, PagesFile, pages); err != nil {
		return err
	}
	if err := appendEach(w, LinksFile, links); err != nil {
		return err
	}
	if known.Robots != "" || known.LLMs != "" || known.RSS != "" {
		if err := w.append(KnownFilesFile, known); err != nil {
			return err
		}
	}
	return w.commit(PagesFile, LinksFile, KnownFilesFile, SitesFile)
}

func (w *Writer) WriteDetection(site model.Site, row map[string]any, evidence []model.Evidence) error {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	if err := w.append(SitesFile, site); err != nil {
		return err
	}
	if err := w.append(AttributesFile, row); err != nil {
		return err
	}
	if err := appendEach(w, EvidenceFile, evidence); err != nil {
		return err
	}
	return w.commit(SitesFile, AttributesFile, EvidenceFile)
}

func appendEach[T any](w *Writer, name string, values []T) error {
	for _, value := range values {
		if err := w.append(name, value); err != nil {
			return err
		}
	}
	return nil
}

func (w *Writer) append(name string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("store: encode %s: %w", name, err)
	}
	if w.format == Parquet {
		current, ok := w.tables[name]
		if !ok {
			return fmt.Errorf("store: %s not opened", tableName(name))
		}
		return current.write(w.directory, w.part, encoded)
	}
	buffer, ok := w.buffers[name]
	if !ok {
		return fmt.Errorf("store: %s not opened", name)
	}
	encoded = append(encoded, '\n')
	if _, err := buffer.Write(encoded); err != nil {
		return fmt.Errorf("store: write %s: %w", name, err)
	}
	return nil
}

func (w *Writer) commit(names ...string) error {
	if w.format == Parquet {
		if w.sites++; w.sites >= w.batch {
			return w.rotate()
		}
		return nil
	}
	for _, name := range names {
		if buffer, ok := w.buffers[name]; ok {
			if err := buffer.Flush(); err != nil {
				return fmt.Errorf("store: flush %s: %w", name, err)
			}
		}
	}
	return nil
}

func (w *Writer) Close() error {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	var failures []error
	if w.format == Parquet && w.sites > 0 {
		failures = append(failures, w.rotate())
	}
	for _, name := range w.order {
		failures = append(failures, w.tables[name].finish(w.directory, w.part))
	}
	for name, buffer := range w.buffers {
		if err := buffer.Flush(); err != nil {
			failures = append(failures, fmt.Errorf("store: flush %s: %w", name, err))
		}
	}
	for name, file := range w.files {
		if err := file.Close(); err != nil {
			failures = append(failures, fmt.Errorf("store: close %s: %w", name, err))
		}
	}
	w.encoder.Close()
	return errors.Join(failures...)
}
