package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

type lines struct {
	source  source
	pending []byte
}

func (l *lines) next() ([]byte, error) {
	if l.pending != nil {
		line := l.pending
		l.pending = nil
		return line, nil
	}
	return l.source.next()
}

func (l *lines) decode(target any) error {
	line, err := l.next()
	if err != nil {
		return err
	}
	if err := json.Unmarshal(line, target); err != nil {
		return fmt.Errorf("store: decode: %w", err)
	}
	return nil
}

func (l *lines) decodeIf(target any, belongs func() bool) (bool, error) {
	line, err := l.next()
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(line, target); err != nil {
		return false, fmt.Errorf("store: decode: %w", err)
	}
	if !belongs() {
		l.pending = slices.Clone(line)
		return false, nil
	}
	return true, nil
}
