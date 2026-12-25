package shard

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"slices"

	"github.com/simonbalfe/pagelode/internal/model"
)

type hardPoolEntry struct {
	companyID string
	website   string
	reason    string
}

func hardReason(site model.Site) string {
	if site.Blocked || site.CrawlStatus == model.StatusBlocked {
		if site.AntibotVendor != "" {
			return "blocked:" + site.AntibotVendor
		}
		if site.HasCloudflare != nil && *site.HasCloudflare {
			return "blocked:cloudflare"
		}
		return "blocked"
	}
	if site.RenderSkipped {
		return "needs_js"
	}
	if site.SiteTimeout {
		return "site_timeout"
	}
	if site.CrawlStatus == model.StatusError {
		return "error"
	}
	return ""
}

func buildHardPool(sites map[string]model.Site) ([]byte, int, error) {
	entries := make([]hardPoolEntry, 0)
	for _, site := range sites {
		reason := hardReason(site)
		if reason == "" {
			continue
		}
		entries = append(entries, hardPoolEntry{
			companyID: site.CompanyID,
			website:   site.Website,
			reason:    reason,
		})
	}
	slices.SortFunc(entries, func(a, b hardPoolEntry) int {
		return cmp.Or(cmp.Compare(a.reason, b.reason), cmp.Compare(a.companyID, b.companyID))
	})
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	if err := writer.Write([]string{"company_id", "website", "reason"}); err != nil {
		return nil, 0, err
	}
	for _, entry := range entries {
		if err := writer.Write([]string{entry.companyID, entry.website, entry.reason}); err != nil {
			return nil, 0, err
		}
	}
	writer.Flush()
	return buffer.Bytes(), len(entries), writer.Error()
}
