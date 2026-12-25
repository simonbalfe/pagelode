package store

import (
	"errors"
	"fmt"
	"os"

	"github.com/klauspost/compress/zstd"
	"github.com/simonbalfe/pagelode/internal/model"
)

type Reader struct {
	directory string
	sites     *lines
	pages     *lines
	links     *lines
	known     *lines
	decoder   *zstd.Decoder
}

func Open(directory string) (*Reader, error) {
	format, err := detectFormat(directory)
	if err != nil {
		return nil, err
	}
	decoder, err := zstd.NewReader(nil)
	if err != nil {
		return nil, fmt.Errorf("store: zstd: %w", err)
	}
	reader := &Reader{directory: directory, decoder: decoder}
	for _, table := range []struct {
		name     string
		target   **lines
		optional bool
	}{{SitesFile, &reader.sites, false}, {PagesFile, &reader.pages, false}, {LinksFile, &reader.links, false}, {KnownFilesFile, &reader.known, true}} {
		opened, err := openSource(directory, format, table.name)
		if table.optional && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			reader.Close()
			return nil, err
		}
		*table.target = &lines{source: opened}
	}
	return reader, nil
}

func detectFormat(directory string) (Format, error) {
	if !exists(location(directory, Parquet, SitesFile)) {
		return JSONL, nil
	}
	if exists(location(directory, JSONL, SitesFile)) {
		return "", fmt.Errorf("store: %s holds both jsonl and parquet output", directory)
	}
	return Parquet, nil
}

func (r *Reader) Next() (model.Snapshot, error) {
	var site model.Site
	if err := r.sites.decode(&site); err != nil {
		return model.Snapshot{}, err
	}
	pages, err := r.nextPages(site.CrawlID)
	if err != nil {
		return model.Snapshot{}, err
	}
	links, err := r.nextLinks(site.CrawlID)
	if err != nil {
		return model.Snapshot{}, err
	}
	rss, err := r.nextRSS(site.CrawlID)
	if err != nil {
		return model.Snapshot{}, err
	}
	return model.Snapshot{Site: site, Pages: pages, Links: links, RSS: rss}, nil
}

func (r *Reader) nextPages(crawl string) ([]model.Page, error) {
	var pages []model.Page
	for {
		var page model.Page
		ok, err := r.pages.decodeIf(&page, func() bool { return page.CrawlID == crawl })
		if err != nil || !ok {
			return pages, err
		}
		if err := r.loadHTML(&page); err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
}

func (r *Reader) nextLinks(crawl string) ([]model.Link, error) {
	var links []model.Link
	for {
		var link model.Link
		ok, err := r.links.decodeIf(&link, func() bool { return link.CrawlID == crawl })
		if err != nil || !ok {
			return links, err
		}
		links = append(links, link)
	}
}

func (r *Reader) nextRSS(crawl string) (string, error) {
	var rss string
	for r.known != nil && crawl != "" {
		var known KnownFiles
		ok, err := r.known.decodeIf(&known, func() bool { return known.CrawlID == crawl })
		if err != nil || !ok {
			return rss, err
		}
		rss = known.RSS
	}
	return rss, nil
}

func (r *Reader) Close() {
	for _, opened := range []*lines{r.sites, r.pages, r.links, r.known} {
		if opened != nil {
			opened.source.close()
		}
	}
	r.decoder.Close()
}
