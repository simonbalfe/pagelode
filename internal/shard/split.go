package shard

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/simonbalfe/pagelode/internal/archive"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/pipeline"
)

const r2Scheme = "r2:"

func Split(ctx context.Context, objects archive.Objects, input string, run string, size int, seed uint64) (int, error) {
	if strings.Trim(run, "/") == "" {
		return 0, errors.New("shard: split needs a run")
	}
	if size <= 0 {
		return 0, errors.New("shard: shard size must be positive")
	}
	existing, err := objects.List(ctx, shardsPrefix(run))
	if err != nil {
		return 0, err
	}
	if len(existing) > 0 {
		return 0, fmt.Errorf("shard: %s already holds %d shards; pick another run", shardsPrefix(run), len(existing))
	}
	inputs, err := readInputs(ctx, objects, input)
	if err != nil {
		return 0, err
	}
	if len(inputs) == 0 {
		return 0, fmt.Errorf("shard: %s holds no sites", input)
	}
	pipeline.Shuffle(inputs, seed)
	count := 0
	for start := 0; start < len(inputs); start += size {
		count++
		encoded, err := encodeShard(inputs[start:min(start+size, len(inputs))])
		if err != nil {
			return count - 1, err
		}
		if err := objects.PutBytes(ctx, shardKey(run, count), encoded); err != nil {
			return count - 1, err
		}
	}
	return count, nil
}

func readInputs(ctx context.Context, objects archive.Objects, input string) ([]crawl.Input, error) {
	key, remote := strings.CutPrefix(input, r2Scheme)
	if !remote {
		return pipeline.ReadInputs(input)
	}
	directory, err := os.MkdirTemp("", "shard-input-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	local := filepath.Join(directory, "input.csv")
	if err := objects.GetFile(ctx, key, local); err != nil {
		return nil, err
	}
	return pipeline.ReadInputs(local)
}

func encodeShard(inputs []crawl.Input) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	if err := writer.Write([]string{"company_id", "website"}); err != nil {
		return nil, err
	}
	for _, current := range inputs {
		if err := writer.Write([]string{current.CompanyID, current.Website}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buffer.Bytes(), writer.Error()
}
