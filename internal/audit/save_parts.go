package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const archivePartBytes = 5_000_000

type archivePart struct {
	path   string
	key    string
	sha256 string
	bytes  int64
}

func (s *savedRun) split(archive string) error {
	source, err := os.Open(archive)
	if err != nil {
		return fmt.Errorf("audit: split archive: %w", err)
	}
	defer source.Close()
	for index := 0; ; index++ {
		part, err := writePart(source, archive, index, s.id)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("audit: split archive: %w", err)
		}
		s.parts = append(s.parts, part)
	}
}

func writePart(source io.Reader, archive string, index int, runID string) (archivePart, error) {
	name := fmt.Sprintf("%s.part-%03d", filepath.Base(archive), index)
	path := filepath.Join(filepath.Dir(archive), name)
	file, err := os.Create(path)
	if err != nil {
		return archivePart{}, err
	}
	hasher := sha256.New()
	written, copyErr := io.CopyN(io.MultiWriter(file, hasher), source, archivePartBytes)
	closeErr := file.Close()
	if written == 0 && errors.Is(copyErr, io.EOF) {
		os.Remove(path)
		return archivePart{}, io.EOF
	}
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		return archivePart{}, copyErr
	}
	if closeErr != nil {
		return archivePart{}, closeErr
	}
	return archivePart{path: path, key: archiveKeyPrefix + runID + "/" + name, sha256: hex.EncodeToString(hasher.Sum(nil)), bytes: written}, nil
}
