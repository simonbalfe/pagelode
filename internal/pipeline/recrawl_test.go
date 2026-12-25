package pipeline

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func TestRecrawlFilter(t *testing.T) {
	if _, err := recrawlFilter("blocked,bogus"); err == nil {
		t.Fatal("unknown term accepted")
	}
	none, err := recrawlFilter("")
	if err != nil || none != nil {
		t.Fatalf("empty list: filter set %v, error %v; want nil filter", none != nil, err)
	}
	match, err := recrawlFilter("blocked, render_skipped,thin")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		site model.Site
		want bool
	}{
		{"blocked", model.Site{CrawlStatus: model.StatusBlocked}, true},
		{"parked not listed", model.Site{CrawlStatus: model.StatusParked}, false},
		{"render skipped", model.Site{CrawlStatus: model.StatusDead, RenderSkipped: true}, true},
		{"thin", model.Site{CrawlStatus: model.StatusPagesCrawled}, true},
		{"crawled with pages", model.Site{CrawlStatus: model.StatusPagesCrawled, PagesCrawled: 3}, false},
		{"dead with no pages is not thin", model.Site{CrawlStatus: model.StatusDead}, false},
	}
	for _, current := range cases {
		if got := match(current.site); got != current.want {
			t.Errorf("%s: recrawl = %v, want %v", current.name, got, current.want)
		}
	}
}
