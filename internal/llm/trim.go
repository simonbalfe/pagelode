package llm

import (
	"regexp"
	"sort"
	"strings"
)

const openingBlockBonus = 100

var (
	cookieBanner = regexp.MustCompile(`(?i)\bcookies?\b.{0,120}\b(accept|consent|agree|preferences|settings|essential|tracking)\b|^(accept|reject|decline|allow)( all)?( cookies)?$`)
	relevantText = regexp.MustCompile(`(?i)customer|client|\bserv(e|es|ing)\b|industr|sector|trusted|case stud|testimonial|partner|pric|\bplans?\b|per month|/mo\b|subscri|platform|software|saas|solution|product|integrat|connect|\bapi\b|\bteams?\b|department|manager|director|founder|owner|small business|enterprise|worldwide|global|countr|region|office|locat|headquarter|europe|america|asia|\buk\b|\busa?\b|about us|we are|our mission|we help|\bai\b|artificial intelligence|machine learning|crypto|blockchain|web3|book|schedule|appointment|demo|calendar|certif|\biso\b|soc ?2|gdpr|hipaa`)
)

func lineKey(line string) string {
	return strings.ToLower(collapse(line))
}

func dropRepeatedLines(pages []bundlePage) []bundlePage {
	seen := map[string]bool{}
	for i := range pages {
		var kept []string
		for _, line := range strings.Split(pages[i].text, "\n") {
			key := lineKey(line)
			if key == "" {
				kept = append(kept, "")
				continue
			}
			if seen[key] || cookieBanner.MatchString(key) {
				continue
			}
			seen[key] = true
			kept = append(kept, line)
		}
		pages[i].text = strings.TrimSpace(blankLines.ReplaceAllString(strings.Join(kept, "\n"), "\n\n"))
	}
	return pages
}

type scoredBlock struct {
	index int
	text  string
	score int
}

func keepRelevant(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	blocks := strings.Split(text, "\n\n")
	scored := make([]scoredBlock, 0, len(blocks))
	for i, block := range blocks {
		score := len(relevantText.FindAllStringIndex(block, -1)) * 1000 / (len(block) + 200)
		if i == 0 {
			score += openingBlockBonus
		}
		scored = append(scored, scoredBlock{index: i, text: block, score: score})
	}
	sort.SliceStable(scored, func(a, b int) bool { return scored[a].score > scored[b].score })
	keep := map[int]bool{}
	used := 0
	for _, block := range scored {
		if used+len(block.text)+2 > limit {
			continue
		}
		keep[block.index] = true
		used += len(block.text) + 2
	}
	if len(keep) == 0 {
		return truncate(text, limit)
	}
	var kept []string
	for i, block := range blocks {
		if keep[i] {
			kept = append(kept, block)
		}
	}
	return strings.Join(kept, "\n\n")
}
