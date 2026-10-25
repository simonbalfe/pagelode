package google

import (
	"context"
	"regexp"
	"strings"
	"sync"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

const resolveWorkers = 8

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

	plain := fetch.Session{UserAgent: session.UserAgent, ProxyURL: session.ProxyURL}
	resolved := make(map[string]string, len(targets))
	var mu sync.Mutex
	var workers sync.WaitGroup
	jobs := make(chan string)
	for range min(resolveWorkers, len(targets)) {
		workers.Go(func() {
			for target := range jobs {
				location, err := s.http.Location(ctx, target, plain)
				if err != nil || strings.HasPrefix(location, origin+"goto?") {
					continue
				}
				mu.Lock()
				resolved[target] = location
				mu.Unlock()
			}
		})
	}
	for _, target := range targets {
		jobs <- target
	}
	close(jobs)
	workers.Wait()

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
