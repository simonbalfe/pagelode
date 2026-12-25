package audit

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

//go:embed golden.json
var goldenFile []byte

type goldenLink struct {
	Href     string `json:"href"`
	Anchor   string `json:"anchor"`
	Internal bool   `json:"internal"`
	Sitemap  string `json:"sitemap"`
	Lastmod  string `json:"lastmod"`
}

type goldenExpect struct {
	Equals   json.RawMessage `json:"equals"`
	Contains []string        `json:"contains"`
	Excludes []string        `json:"excludes"`
	Empty    bool            `json:"empty"`
}

type goldenCase struct {
	ID           string              `json:"id"`
	Attribute    string              `json:"attribute"`
	Why          string              `json:"why"`
	PageType     string              `json:"page_type"`
	Markdown     string              `json:"markdown"`
	HTML         string              `json:"html"`
	Links        []goldenLink        `json:"links"`
	MX           []string            `json:"mx"`
	TXT          []string            `json:"txt"`
	DMARC        []string            `json:"dmarc"`
	NameServers  []string            `json:"name_servers"`
	FinalDomain  string              `json:"final_domain"`
	URL          string              `json:"url"`
	Registration *model.Registration `json:"registration"`
	AdLibraries  []model.AdLibrary   `json:"ad_libraries"`
	RSS          string              `json:"rss"`
	Expect       goldenExpect        `json:"expect"`
}

type goldenOutcome struct {
	goldenCase
	passed bool
	actual string
}

func loadGolden() ([]goldenCase, error) {
	var cases []goldenCase
	if err := json.Unmarshal(goldenFile, &cases); err != nil {
		return nil, fmt.Errorf("audit: golden cases: %w", err)
	}
	known := map[string]bool{}
	for _, attribute := range detect.Attributes {
		known[attribute.Name] = true
	}
	seen := map[string]bool{}
	for _, item := range cases {
		switch {
		case !known[item.Attribute]:
			return nil, fmt.Errorf("audit: golden case %s: %s is not in detect.Attributes", item.ID, item.Attribute)
		case seen[item.ID]:
			return nil, fmt.Errorf("audit: golden case %s is defined twice", item.ID)
		}
		seen[item.ID] = true
	}
	return cases, nil
}

func runGoldenCase(ctx context.Context, item goldenCase) goldenOutcome {
	snapshot := goldenSnapshot(item)
	result, _ := detect.Run(ctx, snapshot, nil, time.Now().UTC())
	detect.Forget(snapshot.Site.CrawlID)
	value := result.Row[item.Attribute]
	outcome := goldenOutcome{goldenCase: item, actual: describeValue(value)}
	outcome.passed = item.Expect.satisfiedBy(value)
	return outcome
}

func (e goldenExpect) satisfiedBy(value any) bool {
	if len(e.Equals) > 0 {
		var want, got any
		if json.Unmarshal(e.Equals, &want) != nil {
			return false
		}
		encoded, err := json.Marshal(value)
		if err != nil || json.Unmarshal(encoded, &got) != nil {
			return false
		}
		return reflect.DeepEqual(want, got)
	}
	items, _ := value.([]string)
	if e.Empty && len(items) > 0 {
		return false
	}
	for _, want := range e.Contains {
		if !slices.Contains(items, want) {
			return false
		}
	}
	for _, unwanted := range e.Excludes {
		if slices.Contains(items, unwanted) {
			return false
		}
	}
	return true
}

func (e goldenExpect) describe() string {
	switch {
	case len(e.Equals) > 0:
		return "equals " + string(e.Equals)
	case e.Empty:
		return "empty list"
	}
	var parts []string
	if len(e.Contains) > 0 {
		parts = append(parts, "contains "+strings.Join(e.Contains, ", "))
	}
	if len(e.Excludes) > 0 {
		parts = append(parts, "excludes "+strings.Join(e.Excludes, ", "))
	}
	return strings.Join(parts, " and ")
}

func describeValue(value any) string {
	if value == nil {
		return "null"
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

func goldenSnapshot(item goldenCase) model.Snapshot {
	live, parked := true, false
	crawlID := "golden-" + item.ID
	site := model.Site{
		CompanyID: "golden", CrawlID: crawlID, CrawlStatus: model.StatusPagesCrawled,
		Website: "https://example.com", FinalURL: "https://example.com/", FinalDomain: "example.com",
		IsLive: &live, IsParkedDomain: &parked, NameServers: item.NameServers, Registration: item.Registration,
		AdLibraries: item.AdLibraries,
	}
	if item.FinalDomain != "" {
		site.FinalDomain = item.FinalDomain
	}
	if item.MX != nil || item.TXT != nil || item.DMARC != nil {
		site.MailDNS = &model.MailDNS{Domain: "example.com", MX: item.MX, TXT: item.TXT, DMARC: item.DMARC}
	}
	pageType := item.PageType
	if pageType == "" {
		pageType = model.PageHome
	}
	snapshot := model.Snapshot{Site: site, RSS: item.RSS}
	if pageType != model.PageHome {
		snapshot.Pages = append(snapshot.Pages, goldenPage(crawlID, model.PageHome, "Welcome to Example", ""))
	}
	page := goldenPage(crawlID, pageType, item.Markdown, item.HTML)
	if item.URL != "" {
		page.RequestedURL, page.FinalURL = item.URL, item.URL
	}
	snapshot.Pages = append(snapshot.Pages, page)
	for _, link := range item.Links {
		snapshot.Links = append(snapshot.Links, goldenLinkRow(crawlID, link))
	}
	return snapshot
}

func goldenPage(crawlID string, pageType string, markdown string, html string) model.Page {
	address := "https://example.com/"
	if pageType != model.PageHome {
		address += strings.ReplaceAll(pageType, "_", "-")
	}
	if !strings.Contains(strings.ToLower(html), "<html") {
		html = `<html lang="en"><head><meta name="viewport" content="width=device-width"><title>Example</title></head><body>` + html + markdown + `</body></html>`
	}
	return model.Page{
		PageID: crawlID + ":" + pageType, CompanyID: "golden", CrawlID: crawlID, PageType: pageType, PageTypes: []string{pageType},
		RequestedURL: address, FinalURL: address, HTTPStatus: 200, FetchMethod: model.FetchHTTP,
		Title: "Example", Markdown: markdown, HTML: html, WordCount: len(strings.Fields(markdown)),
		FetchedAt: time.Now().UTC(),
	}
}

func goldenLinkRow(crawlID string, link goldenLink) model.Link {
	host := ""
	if parsed, err := url.Parse(link.Href); err == nil {
		host = strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	}
	row := model.Link{
		CompanyID: "golden", CrawlID: crawlID, SourceURL: "https://example.com/", SourcePageType: model.PageHome,
		HrefRaw: link.Href, URLNormalized: link.Href, LinkDomain: host, IsInternal: link.Internal,
		AnchorText: link.Anchor, Region: model.RegionNav, SeenOnPages: 1, DiscoveredAt: time.Now().UTC(),
	}
	if link.Sitemap != "" {
		row.SourceURL, row.Region = link.Sitemap, model.RegionSitemap
	}
	if lastmod, err := time.Parse(time.RFC3339, link.Lastmod); err == nil {
		row.Lastmod = &lastmod
	}
	return row
}
