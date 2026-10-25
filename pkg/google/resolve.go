package google

import (
	"context"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

var gotoLink = regexp.MustCompile(`https://www\.google\.com/goto\?[^\s)]+`)

func (s *Service) resolveLinks(ctx context.Context, search *Search, session fetch.Session) {
	var targets []string
	seen := make(map[string]bool)
	add := func(link string) {
		if strings.HasPrefix(link, origin+"goto?") && !seen[link] {
			seen[link] = true
			targets = append(targets, link)
		}
	}
	for _, result := range search.Results {
		add(result.URL)
	}
	if search.AIOverview != nil {
		for _, source := range search.AIOverview.Sources {
			add(source.URL)
		}
		for _, link := range gotoLink.FindAllString(search.AIOverview.Markdown, -1) {
			add(link)
		}
	}
	if len(targets) == 0 {
		return
	}

	resolved, err := s.http.Locations(ctx, targets, fetch.Session{UserAgent: session.UserAgent, ProxyURL: session.ProxyURL})
	if err != nil {
		return
	}
	for target, location := range resolved {
		if strings.HasPrefix(location, origin+"goto?") {
			delete(resolved, target)
		}
	}

	for index, result := range search.Results {
		if location, ok := resolved[result.URL]; ok {
			search.Results[index].URL = location
		}
	}
	if search.AIOverview == nil {
		return
	}
	for index, source := range search.AIOverview.Sources {
		if location, ok := resolved[source.URL]; ok {
			search.AIOverview.Sources[index].URL = location
		}
	}
	search.AIOverview.Markdown = gotoLink.ReplaceAllStringFunc(search.AIOverview.Markdown, func(link string) string {
		if location, ok := resolved[link]; ok {
			return location
		}
		return link
	})
}
