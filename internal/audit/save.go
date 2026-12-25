package audit

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const archiveKeyPrefix = "audits/"

type archivedFile struct {
	path   string
	sha256 string
	bytes  int64
}

type savedRun struct {
	id            string
	plan          Plan
	card          Scorecard
	results       []Result
	judgments     []Judgment
	files         []archivedFile
	parts         []archivePart
	sqlFiles      []string
	archiveKey    string
	archiveSHA256 string
	archiveBytes  int64
	savedAt       time.Time
}

type SavedPart struct {
	Path string
	Key  string
}

type Saved struct {
	RunID    string
	Archive  string
	Parts    []SavedPart
	SQLFiles []string
}

func (s Saved) Remove() error {
	paths := append([]string{s.Archive}, s.SQLFiles...)
	for _, part := range s.Parts {
		paths = append(paths, part.Path)
	}
	var errs []error
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func Prepare(run string) (Saved, error) {
	absolute, err := filepath.Abs(run)
	if err != nil {
		return Saved{}, fmt.Errorf("audit: save: %w", err)
	}
	saved := savedRun{id: filepath.Base(absolute), savedAt: time.Now().UTC()}
	if err := saved.load(absolute); err != nil {
		return Saved{}, err
	}
	result := Saved{RunID: saved.id, Archive: absolute + ".tar.gz"}
	if err := saved.archive(absolute, result.Archive); err != nil {
		return result, err
	}
	if err := saved.split(result.Archive); err != nil {
		return result, err
	}
	if err := saved.writeSQL(absolute, absolute+".save.sql"); err != nil {
		return result, err
	}
	for _, part := range saved.parts {
		result.Parts = append(result.Parts, SavedPart{Path: part.path, Key: part.key})
	}
	result.SQLFiles = saved.sqlFiles
	return result, nil
}

func (s *savedRun) load(run string) error {
	var err error
	if s.plan, err = readPlan(run); err != nil {
		return err
	}
	if err = readJSONFile(filepath.Join(run, scorecardFile), &s.card); err != nil {
		return err
	}
	if s.results, err = readJSONLines[Result](filepath.Join(run, resultsFile)); err != nil {
		return err
	}
	if s.judgments, err = readJudgments(run); err != nil {
		return err
	}
	return nil
}

func (s *savedRun) archive(run string, path string) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("audit: archive: %w", err)
	}
	hasher := sha256.New()
	compressed := gzip.NewWriter(io.MultiWriter(file, hasher))
	packed := tar.NewWriter(compressed)
	walkErr := filepath.WalkDir(run, func(source string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		relative, err := filepath.Rel(run, source)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		sum, err := addArchiveFile(packed, source, s.id+"/"+relative, info)
		if err != nil {
			return err
		}
		s.files = append(s.files, archivedFile{path: relative, sha256: sum, bytes: info.Size()})
		return nil
	})
	closeErr := closeAll(packed, compressed, file)
	if walkErr != nil {
		return fmt.Errorf("audit: archive: %w", walkErr)
	}
	if closeErr != nil {
		return fmt.Errorf("audit: archive: %w", closeErr)
	}
	stat, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("audit: archive: %w", err)
	}
	s.archiveKey = archiveKeyPrefix + s.id + ".tar.gz"
	s.archiveSHA256 = hex.EncodeToString(hasher.Sum(nil))
	s.archiveBytes = stat.Size()
	return nil
}

func addArchiveFile(packed *tar.Writer, source string, name string, info fs.FileInfo) (string, error) {
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return "", err
	}
	header.Name = name
	if err := packed.WriteHeader(header); err != nil {
		return "", err
	}
	file, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(packed, hasher), file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func closeAll(closers ...io.Closer) error {
	var first error
	for _, closer := range closers {
		if err := closer.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func readJSONFile(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("audit: read %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("audit: read %s: %w", filepath.Base(path), err)
	}
	return nil
}

func readJSONLines[T any](path string) ([]T, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("audit: read %s: %w", filepath.Base(path), err)
	}
	defer file.Close()
	var rows []T
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 64<<20)
	for scanner.Scan() {
		var row T
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return nil, fmt.Errorf("audit: read %s: %w", filepath.Base(path), err)
		}
		rows = append(rows, row)
	}
	return rows, scanner.Err()
}
