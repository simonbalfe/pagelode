package detect

import "testing"

func TestFeedDates(t *testing.T) {
	feed := `<rss><channel><lastBuildDate>Mon, 02 Jan 2026 00:00:00 +0000</lastBuildDate><item><pubDate>Tue, 03 Feb 2026 10:00:00 +0000</pubDate></item><item><pubDate>Wed, 04 Mar 2026 10:00:00 GMT</pubDate></item></channel></rss>`
	dates := feedDates(feed)
	if len(dates) != 2 {
		t.Fatalf("dates = %v", dates)
	}
	when, ok := parseDate(dates[1])
	if !ok || when.Format("2006-01-02") != "2026-03-04" {
		t.Errorf("parseDate(%q) = %v, %v", dates[1], when, ok)
	}
}
