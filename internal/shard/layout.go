package shard

import (
	"fmt"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultSize      = 10_000
	doneMarker       = "_done.json"
	detectDoneMarker = "_detect_done.json"
	hardPoolFile     = "hard_pool.csv"
	heartbeatFile    = "_heartbeat.json"
	shardsDir        = "shards/"
	outDir           = "out/"
)

func root(run string) string {
	return strings.Trim(run, "/") + "/"
}

func shardsPrefix(run string) string {
	return root(run) + shardsDir
}

func shardKey(run string, number int) string {
	return fmt.Sprintf("%sshard-%05d.csv", shardsPrefix(run), number)
}

func outPrefix(run string, number int) string {
	return fmt.Sprintf("%s%sshard=%05d/", root(run), outDir, number)
}

func doneKey(run string, number int) string {
	return outPrefix(run, number) + doneMarker
}

func detectDoneKey(run string, number int) string {
	return outPrefix(run, number) + detectDoneMarker
}

func hardPoolKey(run string, number int) string {
	return outPrefix(run, number) + hardPoolFile
}

func heartbeatKey(run string) string {
	return root(run) + heartbeatFile
}

func shardNumber(key string) (int, bool) {
	name := path.Base(key)
	raw, ok := strings.CutPrefix(name, "shard-")
	if !ok {
		return 0, false
	}
	raw, ok = strings.CutSuffix(raw, ".csv")
	if !ok {
		return 0, false
	}
	number, err := strconv.Atoi(raw)
	return number, err == nil && number > 0
}

func doneNumber(key string) (int, bool) {
	return markerNumber(key, doneMarker)
}

func detectDoneNumber(key string) (int, bool) {
	return markerNumber(key, detectDoneMarker)
}

func markerNumber(key string, marker string) (int, bool) {
	if path.Base(key) != marker {
		return 0, false
	}
	raw, ok := strings.CutPrefix(path.Base(path.Dir(key)), "shard=")
	if !ok {
		return 0, false
	}
	number, err := strconv.Atoi(raw)
	return number, err == nil && number > 0
}

func localDir(work string, run string, number int) string {
	return filepath.Join(work, safe(strings.Trim(run, "/")), fmt.Sprintf("shard-%05d", number))
}

func safe(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, value)
}
