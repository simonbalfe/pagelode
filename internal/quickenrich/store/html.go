package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

func (w *Writer) writeHTML(site model.Site, page model.Page) (string, error) {
	if page.HTML == "" && len(page.Variants) == 0 {
		return "", nil
	}
	relative := filepath.Join(htmlDirectory, safe(site.CrawlID), safe(site.CompanyID), pageFile(page))
	if err := os.MkdirAll(filepath.Join(w.directory, filepath.Dir(relative)), 0o755); err != nil {
		return "", fmt.Errorf("store: html directory: %w", err)
	}
	if err := w.writeCompressed(relative+htmlSuffix, page.HTML); err != nil {
		return "", err
	}
	if page.RawHTML != "" {
		if err := w.writeCompressed(relative+rawSuffix, page.RawHTML); err != nil {
			return "", err
		}
	}
	for index, variant := range page.Variants {
		name := fmt.Sprintf("%s%s%d.%s%s", relative, variantMarker, index, safe(variant.Label), htmlSuffix)
		if err := w.writeCompressed(name, variant.HTML); err != nil {
			return "", err
		}
	}
	return relative + htmlSuffix, nil
}

func (w *Writer) writeCompressed(relative string, content string) error {
	compressed := w.encoder.EncodeAll([]byte(content), nil)
	if err := os.WriteFile(filepath.Join(w.directory, relative), compressed, 0o644); err != nil {
		return fmt.Errorf("store: write html: %w", err)
	}
	return nil
}

func pageFile(page model.Page) string {
	name := page.PageType
	if parts := strings.Split(page.PageID, ":"); len(parts) > 2 {
		name += "-" + parts[len(parts)-1]
	}
	return safe(name)
}

func safe(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, value)
}

func (r *Reader) loadHTML(page *model.Page) error {
	if page.HTMLPath == "" {
		return nil
	}
	html, err := r.readCompressed(page.HTMLPath)
	if err != nil {
		return err
	}
	page.HTML = html
	base := strings.TrimSuffix(page.HTMLPath, htmlSuffix)
	if err := r.loadRaw(page, base); err != nil {
		return err
	}
	return r.loadVariants(page, base)
}

func (r *Reader) loadRaw(page *model.Page, base string) error {
	if _, err := os.Stat(filepath.Join(r.directory, base+rawSuffix)); err != nil {
		return nil
	}
	raw, err := r.readCompressed(base + rawSuffix)
	if err != nil {
		return err
	}
	page.RawHTML = raw
	return nil
}

func (r *Reader) loadVariants(page *model.Page, base string) error {
	variants, err := filepath.Glob(filepath.Join(r.directory, base+variantMarker+"*"+htmlSuffix))
	if err != nil {
		return fmt.Errorf("store: variants: %w", err)
	}
	sort.Strings(variants)
	for _, path := range variants {
		relative, err := filepath.Rel(r.directory, path)
		if err != nil {
			return fmt.Errorf("store: variant path: %w", err)
		}
		content, err := r.readCompressed(relative)
		if err != nil {
			return err
		}
		page.Variants = append(page.Variants, model.Variant{Label: variantLabel(path), HTML: content})
	}
	return nil
}

func variantLabel(path string) string {
	label := strings.TrimSuffix(filepath.Base(path), htmlSuffix)
	if parts := strings.SplitN(label[strings.Index(label, variantMarker)+len(variantMarker):], ".", 2); len(parts) == 2 {
		return parts[1]
	}
	return label
}

func (r *Reader) readCompressed(relative string) (string, error) {
	compressed, err := os.ReadFile(filepath.Join(r.directory, relative))
	if err != nil {
		return "", fmt.Errorf("store: read html: %w", err)
	}
	decoded, err := r.decoder.DecodeAll(compressed, nil)
	if err != nil {
		return "", fmt.Errorf("store: decode %s: %w", relative, err)
	}
	return string(decoded), nil
}
