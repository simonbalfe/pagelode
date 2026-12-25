package detect

import (
	"encoding/xml"
	"slices"
	"strings"
	"time"
)

var dateLayouts = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 MST", "2006-01-02"}

func parseDate(raw string) (time.Time, bool) {
	for _, layout := range dateLayouts {
		candidate := strings.TrimSpace(raw)
		if len(candidate) > len(layout) && layout == "2006-01-02" {
			candidate = candidate[:10]
		}
		if parsed, err := time.Parse(layout, candidate); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func feedDates(feed string) []string {
	var dates []string
	eachFeedDate(feed, func(_ int, _ string, text string) {
		dates = append(dates, text)
	})
	return dates
}

func FeedPostDates(feed string) []string {
	dates := feedPublishDates(feed)
	slices.SortFunc(dates, func(a, b string) int {
		left, _ := parseDate(a)
		right, _ := parseDate(b)
		if order := right.Compare(left); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	return dates
}

func feedPublishDates(feed string) []string {
	byItem := map[int]string{}
	eachFeedDate(feed, func(item int, element string, text string) {
		if element != "updated" || byItem[item] == "" {
			byItem[item] = text
		}
	})
	dates := make([]string, 0, len(byItem))
	for _, text := range byItem {
		dates = append(dates, text)
	}
	return dates
}

func eachFeedDate(feed string, visit func(item int, element string, text string)) {
	decoder := xml.NewDecoder(strings.NewReader(feed))
	decoder.Strict = false
	decoder.Entity = xml.HTMLEntity
	depth, item := 0, 0
	for {
		token, err := decoder.Token()
		if err != nil {
			return
		}
		switch element := token.(type) {
		case xml.StartElement:
			name := strings.ToLower(element.Name.Local)
			switch {
			case name == "item" || name == "entry":
				if depth == 0 {
					item++
				}
				depth++
			case depth > 0 && (name == "pubdate" || name == "published" || name == "updated" || name == "date"):
				var text string
				if decoder.DecodeElement(&text, &element) == nil {
					visit(item, name, text)
				}
			}
		case xml.EndElement:
			if name := strings.ToLower(element.Name.Local); (name == "item" || name == "entry") && depth > 0 {
				depth--
			}
		}
	}
}
