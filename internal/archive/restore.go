package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func RestoreAudit(ctx context.Context, objects Objects, run string) error {
	id := filepath.Base(run)
	if _, err := os.Stat(run); err == nil {
		return fmt.Errorf("archive: %s already exists", run)
	}
	keys, err := objects.List(ctx, auditPrefix+id+"/"+id+".tar.gz.part-")
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return fmt.Errorf("archive: no saved run %s in R2", id)
	}
	slices.Sort(keys)
	readers := make([]io.Reader, 0, len(keys))
	for _, key := range keys {
		part, err := objects.GetBytes(ctx, key)
		if err != nil {
			return err
		}
		readers = append(readers, bytes.NewReader(part))
	}
	unzipped, err := gzip.NewReader(io.MultiReader(readers...))
	if err != nil {
		return fmt.Errorf("archive: restore %s: %w", id, err)
	}
	parent := filepath.Dir(run)
	unpacked := tar.NewReader(unzipped)
	for {
		header, err := unpacked.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("archive: restore %s: %w", id, err)
		}
		target := filepath.Join(parent, filepath.FromSlash(header.Name))
		if !strings.HasPrefix(target, filepath.Join(parent, id)+string(os.PathSeparator)) || header.Typeflag != tar.TypeReg {
			continue
		}
		if err := writeRestored(target, unpacked); err != nil {
			return err
		}
	}
}

func writeRestored(target string, source io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	file, err := os.Create(target)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, source)
	return errors.Join(copyErr, file.Close())
}
