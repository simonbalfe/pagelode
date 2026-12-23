package batch

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func IsTarPart(name string) bool {
	base := path.Base(name)
	return strings.HasSuffix(base, ".tar") || strings.Contains(base, ".tar.part-")
}

func ExtractTarParts(paths []string, dest string) error {
	sorted := slices.Clone(paths)
	slices.Sort(sorted)
	var files []*os.File
	var readers []io.Reader
	defer func() {
		for _, f := range files {
			_ = f.Close()
		}
	}()
	for _, current := range sorted {
		file, err := os.Open(current)
		if err != nil {
			return err
		}
		files = append(files, file)
		readers = append(readers, file)
	}
	return ExtractTarReader(io.MultiReader(readers...), dest)
}

func ExtractTarReader(stream io.Reader, dest string) error {
	reader := tar.NewReader(stream)
	cleanDest := filepath.Clean(dest) + string(os.PathSeparator)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(header.Name))
		if !strings.HasPrefix(filepath.Clean(target), cleanDest) {
			return fmt.Errorf("batch: unsafe tar path %q", header.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, reader)
		if err := errors.Join(copyErr, out.Close()); err != nil {
			return err
		}
	}
}
