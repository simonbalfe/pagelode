package detect

import (
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
)

func TestMissingRequiresSourcePages(t *testing.T) {
	home := model.Page{PageID: "home", CrawlID: t.Name(), PageType: model.PageHome, HTTPStatus: 200, FinalURL: "https://example.com/"}
	row := assemble(model.Snapshot{Site: model.Site{CrawlID: t.Name()}, Pages: []model.Page{home}}, NewFindings(), time.Now()).Row
	cases := map[string]any{
		"has_blog":          false,
		"has_subscriptions": false,
		"has_mcp":           false,
	}
	for attribute, want := range cases {
		if got := row[attribute]; got != want {
			t.Errorf("%s = %v, want %v", attribute, got, want)
		}
	}

	failed := model.Page{PageID: "pricing", CrawlID: t.Name(), PageType: model.PagePricing, HTTPStatus: 500, FinalURL: "https://example.com/pricing"}
	snapshot := model.Snapshot{Site: model.Site{CrawlID: t.Name()}, Pages: []model.Page{home, failed}}
	findings := NewFindings()
	detectPricing(snapshot, findings)
	row = assemble(snapshot, findings, time.Now()).Row
	if got := row["has_subscriptions"]; got != nil {
		t.Errorf("has_subscriptions = %v after failed pricing fetch, want nil", got)
	}

	row = assemble(model.Snapshot{Site: model.Site{CrawlID: t.Name()}}, NewFindings(), time.Now()).Row
	if got := row["has_blog"]; got != nil {
		t.Errorf("has_blog = %v without pages, want nil", got)
	}
}
