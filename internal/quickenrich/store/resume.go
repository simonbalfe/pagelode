package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/simonbalfe/pagelode/internal/model"
)

var crawlTables = []string{SitesFile, PagesFile, LinksFile, KnownFilesFile}

var terminal = map[model.Status]bool{
	model.StatusPagesCrawled:        true,
	model.StatusDetected:            true,
	model.StatusDead:                true,
	model.StatusParked:              true,
	model.StatusBlocked:             true,
	model.StatusRedirectedUnrelated: true,
}

type row struct {
	CompanyID string `json:"company_id"`
	CrawlID   string `json:"crawl_id"`
	CurrentID string `json:"current_crawl_id"`
}

type ResumeOptions struct {
	Format     Format
	KeepCrawls int
	Recrawl    func(model.Site) bool
}

type Resumed struct {
	Done map[string]bool
	plan crawlFilter
}

func Resume(directory string, companies []string, options ResumeOptions) (Resumed, error) {
	format := orDefault(options.Format)
	if err := conflict(directory, format, crawlTables); err != nil {
		return Resumed{}, err
	}
	rerun := make(map[string]bool, len(companies))
	for _, company := range companies {
		rerun[company] = true
	}
	latest, err := latestSites(directory, format)
	if errors.Is(err, os.ErrNotExist) {
		return Resumed{Done: map[string]bool{}}, nil
	}
	if err != nil {
		return Resumed{}, err
	}
	done, keep := finished(rerun, latest, options.Recrawl)
	return Resumed{Done: done, plan: crawlFilter{rerun: rerun, keep: keep, dropped: map[string]bool{}}}, nil
}

func Compact(directory string, resumed Resumed, options ResumeOptions) error {
	if resumed.plan.rerun == nil {
		return nil
	}
	format := orDefault(options.Format)
	filter := resumed.plan
	if err := filter.compact(directory, format); err != nil {
		return err
	}
	if options.KeepCrawls > 0 {
		return retain(directory, filter.rerun, filter.keep, options.KeepCrawls)
	}
	return removeHTML(directory, filter.dropped)
}

func latestSites(directory string, format Format) (map[string]model.Site, error) {
	latest := map[string]model.Site{}
	err := scan(directory, format, SitesFile, func(line []byte) error {
		var site model.Site
		if err := json.Unmarshal(line, &site); err != nil {
			return fmt.Errorf("store: decode %s: %w", SitesFile, err)
		}
		latest[site.CompanyID] = site
		return nil
	})
	return latest, err
}

func finished(rerun map[string]bool, latest map[string]model.Site, recrawl func(model.Site) bool) (map[string]bool, map[string]string) {
	done := map[string]bool{}
	keep := map[string]string{}
	for company := range rerun {
		if site, ok := latest[company]; ok && site.CrawlID != "" && terminal[site.CrawlStatus] && (recrawl == nil || !recrawl(site)) {
			done[company] = true
			keep[company] = site.CrawlID
		}
	}
	return done, keep
}

type crawlFilter struct {
	rerun   map[string]bool
	keep    map[string]string
	dropped map[string]bool
}

func (f *crawlFilter) compact(directory string, format Format) error {
	for _, name := range crawlTables {
		if err := compactTable(directory, format, name, f.table(name)); err != nil {
			return err
		}
	}
	return nil
}

func (f *crawlFilter) table(name string) func([]byte) (bool, error) {
	seen := map[string]bool{}
	return func(line []byte) (bool, error) {
		var current row
		if err := json.Unmarshal(line, &current); err != nil {
			return false, fmt.Errorf("store: decode %s: %w", name, err)
		}
		if name == SitesFile {
			return f.keepSite(current, seen), nil
		}
		return !f.rerun[current.CompanyID] || current.CrawlID != "" && current.CrawlID == f.keep[current.CompanyID], nil
	}
}

func (f *crawlFilter) keepSite(current row, seen map[string]bool) bool {
	if !f.rerun[current.CompanyID] {
		return true
	}
	id, kept := current.CurrentID, f.keep[current.CompanyID]
	if id == "" || id != kept || seen[id] {
		if id != "" && id != kept {
			f.dropped[id] = true
		}
		return false
	}
	seen[id] = true
	return true
}

func removeHTML(directory string, crawls map[string]bool) error {
	for id := range crawls {
		if err := os.RemoveAll(filepath.Join(directory, htmlDirectory, safe(id))); err != nil {
			return fmt.Errorf("store: remove html %s: %w", id, err)
		}
	}
	return nil
}
