package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

var siteSummaryFields = []string{"company_id", "website", "crawl_status", "last_error", "is_live", "http_status", "final_url", "redirect_type", "is_parked_domain", "parked_vendor", "has_js_rendering", "has_antibot_software", "antibot_vendor", "has_cloudflare", "pages_found", "pages_crawled", "site_language", "site_timeout", "llm_cost_usd"}

type batchData struct {
	Batch          batchProgress     `json:"batch"`
	Sites          []json.RawMessage `json:"sites"`
	Attributes     []json.RawMessage `json:"attributes"`
	PageTypeCounts map[string]int    `json:"page_type_counts"`
}

type siteDetail struct {
	Site     json.RawMessage   `json:"site"`
	Pages    []json.RawMessage `json:"pages"`
	Evidence []json.RawMessage `json:"evidence"`
}

func (q *batchQueue) data(id string) (batchData, error) {
	progress, err := q.progress(id)
	if err != nil {
		return batchData{}, err
	}
	crawled := filepath.Join(q.path(id), batchCrawlDir)
	detected := filepath.Join(q.path(id), batchDetectDir)
	sites, err := latestByCompany(filepath.Join(crawled, store.SitesFile), filepath.Join(detected, store.SitesFile))
	if err != nil {
		return batchData{}, err
	}
	for index, site := range sites {
		sites[index] = onlyFields(site, siteSummaryFields)
	}
	attributes, err := latestByCompany(filepath.Join(detected, store.AttributesFile))
	if err != nil {
		return batchData{}, err
	}
	counts, err := pageTypeCounts(filepath.Join(crawled, store.PagesFile))
	if err != nil {
		return batchData{}, err
	}
	return batchData{Batch: progress, Sites: sites, Attributes: attributes, PageTypeCounts: counts}, nil
}

func (q *batchQueue) siteDetail(id string, companyID string) (siteDetail, error) {
	crawled := filepath.Join(q.path(id), batchCrawlDir)
	detected := filepath.Join(q.path(id), batchDetectDir)
	var detail siteDetail
	for _, path := range []string{filepath.Join(crawled, store.SitesFile), filepath.Join(detected, store.SitesFile)} {
		rows, err := matchingRows(path, companyID)
		if err != nil {
			return siteDetail{}, err
		}
		if len(rows) > 0 {
			detail.Site = rows[len(rows)-1]
		}
	}
	pages, err := pagesWithoutMarkdown(filepath.Join(crawled, store.PagesFile), companyID)
	if err != nil {
		return siteDetail{}, err
	}
	evidence, err := matchingRows(filepath.Join(detected, store.EvidenceFile), companyID)
	if err != nil {
		return siteDetail{}, err
	}
	detail.Pages, detail.Evidence = pages, evidence
	return detail, nil
}

func (q *batchQueue) siteLinks(id string, companyID string) ([]json.RawMessage, error) {
	return matchingRows(filepath.Join(q.path(id), batchCrawlDir, store.LinksFile), companyID)
}

func (q *batchQueue) pageMarkdown(id string, pageID string) (string, error) {
	markdown := ""
	err := eachRow(filepath.Join(q.path(id), batchCrawlDir, store.PagesFile), func(line []byte) bool {
		var page struct {
			PageID   string `json:"page_id"`
			Markdown string `json:"markdown"`
		}
		if json.Unmarshal(line, &page) != nil || page.PageID != pageID {
			return true
		}
		markdown = page.Markdown
		return false
	})
	return markdown, err
}

func latestByCompany(paths ...string) ([]json.RawMessage, error) {
	order := []string{}
	latest := map[string]json.RawMessage{}
	for _, path := range paths {
		err := eachRow(path, func(line []byte) bool {
			var site struct {
				CompanyID string `json:"company_id"`
			}
			if json.Unmarshal(line, &site) != nil || site.CompanyID == "" {
				return true
			}
			if _, seen := latest[site.CompanyID]; !seen {
				order = append(order, site.CompanyID)
			}
			latest[site.CompanyID] = append(json.RawMessage(nil), line...)
			return true
		})
		if err != nil {
			return nil, err
		}
	}
	sites := make([]json.RawMessage, 0, len(order))
	for _, companyID := range order {
		sites = append(sites, latest[companyID])
	}
	return sites, nil
}

func onlyFields(raw json.RawMessage, fields []string) json.RawMessage {
	var row map[string]json.RawMessage
	if json.Unmarshal(raw, &row) != nil {
		return raw
	}
	kept := make(map[string]json.RawMessage, len(fields))
	for _, field := range fields {
		if value, ok := row[field]; ok {
			kept[field] = value
		}
	}
	trimmed, err := json.Marshal(kept)
	if err != nil {
		return raw
	}
	return trimmed
}

func pageTypeCounts(path string) (map[string]int, error) {
	counts := map[string]int{}
	err := eachRow(path, func(line []byte) bool {
		var page struct {
			PageType string `json:"page_type"`
		}
		if json.Unmarshal(line, &page) == nil && page.PageType != "" {
			counts[page.PageType]++
		}
		return true
	})
	return counts, err
}

func pagesWithoutMarkdown(path string, companyID string) ([]json.RawMessage, error) {
	pages := []json.RawMessage{}
	err := eachRow(path, func(line []byte) bool {
		var owner struct {
			CompanyID string `json:"company_id"`
		}
		if json.Unmarshal(line, &owner) != nil || owner.CompanyID != companyID {
			return true
		}
		var page map[string]json.RawMessage
		if json.Unmarshal(line, &page) != nil {
			return true
		}
		delete(page, "markdown")
		if trimmed, err := json.Marshal(page); err == nil {
			pages = append(pages, trimmed)
		}
		return true
	})
	return pages, err
}

func matchingRows(path string, companyID string) ([]json.RawMessage, error) {
	rows := []json.RawMessage{}
	err := eachRow(path, func(line []byte) bool {
		var row struct {
			CompanyID string `json:"company_id"`
		}
		if json.Unmarshal(line, &row) != nil || companyID != "" && row.CompanyID != companyID {
			return true
		}
		rows = append(rows, append(json.RawMessage(nil), line...))
		return true
	})
	return rows, err
}

func eachRow(path string, visit func(line []byte) bool) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for scanner.Scan() {
		if !visit(scanner.Bytes()) {
			return nil
		}
	}
	return scanner.Err()
}
