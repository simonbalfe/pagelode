package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
)

func crawled(company string, crawl string, status model.Status) (model.Site, []model.Page, []model.Link, KnownFiles) {
	live := true
	started := time.Date(2026, 10, 28, 9, 0, 0, 123456000, time.UTC)
	site := model.Site{CompanyID: company, Website: company + ".com", CrawlID: crawl, CrawlStatus: status, CrawlAttempts: 1, CrawlStartedAt: started, CrawlFinishedAt: &started, IsLive: &live, NameServers: []string{"ns1." + company + ".com"}, Evidence: []model.Evidence{{Attribute: "is_live", Evidence: []model.Proof{{URL: "https://" + company + ".com"}}}}}
	pages := []model.Page{{PageID: crawl + ":home", CompanyID: company, CrawlID: crawl, PageType: model.PageHome, RequestedURL: "https://" + company + ".com", HTTPStatus: 200, FetchMethod: model.FetchHTTP, ResponseHeaders: map[string]string{"server": "nginx"}, WordCount: 42, FetchedAt: started, HTML: "<html>" + company + "</html>", RawHTML: "<raw>", Variants: []model.Variant{{Label: "monthly", HTML: "<m>"}}}}
	links := []model.Link{{CompanyID: company, CrawlID: crawl, SourceURL: "https://" + company + ".com", HrefRaw: "/about", URLNormalized: "https://" + company + ".com/about", IsInternal: true, Region: model.RegionNav, MatchedPageTypes: []string{model.PageAbout}, DiscoveredAt: started}}
	return site, pages, links, KnownFiles{CompanyID: company, CrawlID: crawl, RSS: "https://" + company + ".com/feed"}
}

func writeCrawls(t *testing.T, directory string, options Options, sites [][3]string) {
	t.Helper()
	writer, err := Create(directory, options, crawlTables...)
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range sites {
		site, pages, links, known := crawled(current[0], current[1], model.Status(current[2]))
		if err := writer.WriteCrawl(site, pages, links, known); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}

func readAll(t *testing.T, directory string) []model.Snapshot {
	t.Helper()
	reader, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var snapshots []model.Snapshot
	for {
		snapshot, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return snapshots
		}
		if err != nil {
			t.Fatal(err)
		}
		snapshots = append(snapshots, snapshot)
	}
}

func TestParquetMatchesJSONL(t *testing.T) {
	t.Parallel()
	sites := [][3]string{{"acme", "c1", "pages_crawled"}, {"beta", "c2", "dead"}, {"gamma", "c3", "pages_crawled"}}
	jsonl, parquet := t.TempDir(), t.TempDir()
	writeCrawls(t, jsonl, Options{}, sites)
	writeCrawls(t, parquet, Options{Format: Parquet, Batch: 2}, sites)
	for _, name := range crawlTables {
		for _, part := range []string{"part-00001.parquet", "part-00002.parquet"} {
			if _, err := os.Stat(filepath.Join(parquet, tableName(name), part)); err != nil {
				t.Fatalf("%s/%s: %v", tableName(name), part, err)
			}
		}
	}
	want, got := readAll(t, jsonl), readAll(t, parquet)
	if len(got) != 3 || !reflect.DeepEqual(want, got) {
		t.Fatalf("parquet snapshots differ:\nwant %+v\n got %+v", want, got)
	}
	if got[0].Pages[0].HTML != "<html>acme</html>" || got[0].RSS != "https://acme.com/feed" || got[2].Links[0].MatchedPageTypes[0] != model.PageAbout {
		t.Fatalf("snapshot content lost: %+v", got[0])
	}
}

func TestParquetResumeCompactsAndRecrawls(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	options := Options{Format: Parquet, Batch: 10}
	writeCrawls(t, directory, options, [][3]string{{"acme", "c1", "pages_crawled"}, {"beta", "c2", "error"}, {"gamma", "c3", "dead"}, {"other", "c4", "pages_crawled"}})
	resume := ResumeOptions{Format: Parquet, Recrawl: func(site model.Site) bool { return site.CrawlStatus == model.StatusDead }}
	resumed, err := Resume(directory, []string{"acme", "beta", "gamma"}, resume)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compact(directory, resumed, resume); err != nil {
		t.Fatal(err)
	}
	done := resumed.Done
	if !reflect.DeepEqual(done, map[string]bool{"acme": true}) {
		t.Fatalf("done = %v", done)
	}
	if _, err := os.Stat(filepath.Join(directory, htmlDirectory, "c3")); !os.IsNotExist(err) {
		t.Fatalf("recrawled site html kept: %v", err)
	}
	writeCrawls(t, directory, options, [][3]string{{"gamma", "c5", "pages_crawled"}})
	if _, err := os.Stat(filepath.Join(directory, "sites", "part-00002.parquet")); err != nil {
		t.Fatalf("append did not start a new part: %v", err)
	}
	var crawls []string
	for _, snapshot := range readAll(t, directory) {
		crawls = append(crawls, snapshot.Site.CompanyID+"/"+snapshot.Site.CrawlID+"/"+string(rune('0'+len(snapshot.Pages))))
	}
	if strings.Join(crawls, " ") != "acme/c1/1 other/c4/1 gamma/c5/1" {
		t.Fatalf("crawls after resume = %v", crawls)
	}
}

func TestKeepCrawlsRetainsNewestHTML(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	writeCrawls(t, directory, Options{}, [][3]string{{"acme", "c1", "pages_crawled"}, {"acme", "c2", "pages_crawled"}, {"acme", "c3", "error"}, {"beta", "b1", "pages_crawled"}})
	base := time.Now()
	for index, crawl := range []string{"c1", "c2", "c3"} {
		moment := base.Add(time.Duration(index-3) * time.Hour)
		if err := os.Chtimes(filepath.Join(directory, htmlDirectory, crawl, "acme"), moment, moment); err != nil {
			t.Fatal(err)
		}
	}
	resume := ResumeOptions{KeepCrawls: 3}
	resumed, err := Resume(directory, []string{"acme", "beta"}, resume)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compact(directory, resumed, resume); err != nil {
		t.Fatal(err)
	}
	done := resumed.Done
	if done["acme"] || !done["beta"] {
		t.Fatalf("done = %v", done)
	}
	for crawl, kept := range map[string]bool{"c1": false, "c2": true, "c3": true, "b1": true} {
		_, err := os.Stat(filepath.Join(directory, htmlDirectory, crawl))
		if kept != (err == nil) {
			t.Fatalf("html %s kept=%v, want %v", crawl, err == nil, kept)
		}
	}
	if snapshots := readAll(t, directory); len(snapshots) != 1 || snapshots[0].Site.CrawlID != "b1" {
		t.Fatalf("superseded rows kept: %+v", snapshots)
	}
}

func TestParquetDetectionColumns(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	columns := []Column{{"company_id", Text}, {"crawl_id", Text}, {"detected_at", Timestamp}, {"has_blog", Boolean}, {"certs", JSON}, {"number_of_locations", Integer}, {"lowest_price_amount", Float}}
	writer, err := Create(directory, Options{Fresh: true, Format: Parquet, Attributes: columns}, SitesFile, AttributesFile, EvidenceFile)
	if err != nil {
		t.Fatal(err)
	}
	site, _, _, _ := crawled("acme", "c1", model.StatusDetected)
	row := map[string]any{"company_id": "acme", "crawl_id": "c1", "detected_at": time.Now(), "has_blog": true, "certs": []string{"iso"}, "number_of_locations": 3, "lowest_price_amount": 9.5}
	if err := writer.WriteDetection(site, row, []model.Evidence{{CompanyID: "acme", Attribute: "has_blog", CrawlID: "c1"}}); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteDetection(site, map[string]any{"company_id": "acme", "unknown": 1}, nil); err == nil || !strings.Contains(err.Error(), `no column "unknown"`) {
		t.Fatalf("unknown column error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var lines []string
	if err := scan(directory, Parquet, AttributesFile, func(line []byte) error {
		lines = append(lines, string(line))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], `"certs":["iso"]`) || !strings.Contains(lines[0], `"number_of_locations":3`) || !strings.Contains(lines[0], `"lowest_price_amount":9.5`) || !strings.Contains(lines[0], `"has_blog":true`) {
		t.Fatalf("attribute rows = %v", lines)
	}
}

func TestFormatConflict(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	writeCrawls(t, directory, Options{}, [][3]string{{"acme", "c1", "pages_crawled"}})
	if _, err := Resume(directory, []string{"acme"}, ResumeOptions{Format: Parquet}); err == nil || !strings.Contains(err.Error(), "--format jsonl") {
		t.Fatalf("resume conflict error = %v", err)
	}
	if _, err := Create(directory, Options{Format: Parquet}, crawlTables...); err == nil {
		t.Fatal("create accepted mixed formats")
	}
}
