package shard

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

type Counts struct {
	Sites         int            `json:"sites"`
	PagesCrawled  int            `json:"pages_crawled"`
	Status        map[string]int `json:"status"`
	DeadReasons   map[string]int `json:"dead_reasons"`
	RenderSkipped int            `json:"render_skipped"`
	SiteTimeout   int            `json:"site_timeout"`
	HardPool      int            `json:"hard_pool,omitempty"`
	LocalBytes    int64          `json:"local_bytes"`
	HTMLBytes     int64          `json:"html_bytes"`
}

func analyzeCrawl(crawl string) (Counts, []byte, error) {
	latest := map[string]model.Site{}
	err := store.ScanTable(crawl, store.SitesFile, func(line []byte) error {
		var site model.Site
		if err := json.Unmarshal(line, &site); err != nil {
			return err
		}
		latest[site.CompanyID] = site
		return nil
	})
	counts := Counts{Status: map[string]int{}, DeadReasons: map[string]int{}}
	if err != nil {
		return counts, nil, err
	}
	for _, site := range latest {
		counts.add(site)
	}
	poolCSV, poolCount, err := buildHardPool(latest)
	if err != nil {
		return counts, nil, err
	}
	counts.HardPool = poolCount
	counts.LocalBytes, counts.HTMLBytes, err = diskBytes(crawl)
	return counts, poolCSV, err
}

func (c *Counts) add(site model.Site) {
	c.Sites++
	c.PagesCrawled += site.PagesCrawled
	c.Status[string(site.CrawlStatus)]++
	if site.CrawlStatus == model.StatusDead {
		c.DeadReasons[liveRule(site)]++
	}
	if site.RenderSkipped {
		c.RenderSkipped++
	}
	if site.SiteTimeout {
		c.SiteTimeout++
	}
}

func (c *Counts) merge(other Counts) {
	c.Sites += other.Sites
	c.PagesCrawled += other.PagesCrawled
	c.RenderSkipped += other.RenderSkipped
	c.SiteTimeout += other.SiteTimeout
	c.HardPool += other.HardPool
	c.LocalBytes += other.LocalBytes
	c.HTMLBytes += other.HTMLBytes
	for status, count := range other.Status {
		c.Status[status] += count
	}
	for reason, count := range other.DeadReasons {
		c.DeadReasons[reason] += count
	}
}

func liveRule(site model.Site) string {
	rule := ""
	for _, evidence := range site.Evidence {
		if evidence.Attribute != "is_live" {
			continue
		}
		for _, proof := range evidence.Evidence {
			rule = max(rule, proof.Rule)
		}
	}
	if rule == "" {
		return "unknown"
	}
	return rule
}

func diskBytes(crawl string) (int64, int64, error) {
	var total, html int64
	htmlRoot := store.HTMLDir(crawl) + string(filepath.Separator)
	err := filepath.WalkDir(crawl, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		if strings.HasPrefix(path, htmlRoot) {
			html += info.Size()
		}
		return nil
	})
	return total, html, err
}
