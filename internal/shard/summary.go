package shard

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/simonbalfe/pagelode/internal/archive"
)

const projectedSites = 30_000_000

type Summary struct {
	Run          string
	Shards       int
	Done         int
	Restarts     int
	First        time.Time
	Last         time.Time
	CrawlSeconds float64
	Counts
}

func Summarize(ctx context.Context, objects archive.Objects, run string) (Summary, error) {
	summary := Summary{Run: run, Counts: Counts{Status: map[string]int{}, DeadReasons: map[string]int{}}}
	shards, err := objects.List(ctx, shardsPrefix(run))
	if err != nil {
		return summary, err
	}
	for _, key := range shards {
		if _, ok := shardNumber(key); ok {
			summary.Shards++
		}
	}
	done, err := doneShards(ctx, objects, run)
	if err != nil {
		return summary, err
	}
	for _, number := range slices.Sorted(maps.Keys(done)) {
		raw, err := objects.GetBytes(ctx, doneKey(run, number))
		if err != nil {
			return summary, err
		}
		var marker Marker
		if err := json.Unmarshal(raw, &marker); err != nil {
			return summary, fmt.Errorf("shard: decode marker %d: %w", number, err)
		}
		summary.add(marker)
	}
	return summary, nil
}

func (s *Summary) add(marker Marker) {
	s.Done++
	s.Restarts += marker.Restarts
	s.CrawlSeconds += marker.CrawlSeconds
	if s.First.IsZero() || marker.StartedAt.Before(s.First) {
		s.First = marker.StartedAt
	}
	if marker.UploadedAt.After(s.Last) {
		s.Last = marker.UploadedAt
	}
	s.merge(marker.Counts)
}

func (s Summary) Elapsed() time.Duration {
	return s.Last.Sub(s.First)
}

func (s Summary) WallRate() float64 {
	if s.Elapsed() <= 0 {
		return 0
	}
	return float64(s.Sites) / s.Elapsed().Seconds()
}

func (s Summary) CrawlRate() float64 {
	if s.CrawlSeconds <= 0 {
		return 0
	}
	return float64(s.Sites) / s.CrawlSeconds
}

func hoursFor(sites int, rate float64, boxes int) float64 {
	if rate <= 0 || boxes <= 0 {
		return 0
	}
	return float64(sites) / (rate * float64(boxes)) / 3600
}

func (s Summary) Print(out io.Writer, boxes int) error {
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	rate := s.WallRate()
	fmt.Fprintf(table, "run\t%s\n", s.Run)
	fmt.Fprintf(table, "shards done\t%d of %d (%d restarts)\n", s.Done, s.Shards, s.Restarts)
	fmt.Fprintf(table, "sites done\t%d (%d pages)\n", s.Sites, s.PagesCrawled)
	fmt.Fprintf(table, "elapsed\t%.2f h, first shard start to last upload\n", s.Elapsed().Hours())
	fmt.Fprintf(table, "sites per second\t%.2f wall, %.2f while crawling\n", rate, s.CrawlRate())
	fmt.Fprintf(table, "hours per 1M\t%.1f\n", hoursFor(1_000_000, rate, 1))
	fmt.Fprintf(table, "30M on 1 box\t%.0f h\n", hoursFor(projectedSites, rate, 1))
	fmt.Fprintf(table, "30M on %d boxes\t%.0f h\n", boxes, hoursFor(projectedSites, rate, boxes))
	if s.Sites > 0 {
		fmt.Fprintf(table, "disk per 10k sites\t%.2f GB (%.2f GB html)\n", gigabytesPer(s.LocalBytes, s.Sites), gigabytesPer(s.HTMLBytes, s.Sites))
	}
	fmt.Fprintln(table)
	fmt.Fprintln(table, "status\tsites\tpercent")
	printCounts(table, s.Status, s.Sites)
	fmt.Fprintf(table, "render_skipped (flag)\t%d\t%.1f\n", s.RenderSkipped, percent(s.RenderSkipped, s.Sites))
	fmt.Fprintf(table, "site_timeout (flag)\t%d\t%.1f\n", s.SiteTimeout, percent(s.SiteTimeout, s.Sites))
	fmt.Fprintf(table, "hard_pool (flag)\t%d\t%.1f\n", s.HardPool, percent(s.HardPool, s.Sites))
	fmt.Fprintln(table)
	fmt.Fprintln(table, "dead reason\tsites\tpercent of all")
	printCounts(table, s.DeadReasons, s.Sites)
	return table.Flush()
}

func printCounts(out io.Writer, counts map[string]int, total int) {
	names := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	})
	for _, name := range names {
		fmt.Fprintf(out, "%s\t%d\t%.1f\n", name, counts[name], percent(counts[name], total))
	}
}

func percent(count int, total int) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(count) / float64(total)
}

func gigabytesPer(bytes int64, sites int) float64 {
	return float64(bytes) / float64(sites) * 10_000 / 1e9
}
