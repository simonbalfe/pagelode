package audit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

const maxFailureGroups = 25

func (s *crawlScan) render(screen *screen, options VerifyOptions, step int, steps int) {
	screen.step(step+1, steps, "Results")
	s.renderStatuses(screen)
	s.renderSignals(screen, options)
	s.renderRules(screen, options)
	s.renderFailures(screen, options)
	s.renderStability(screen)
}

func (s *crawlScan) renderStatuses(screen *screen) {
	order := []model.Status{model.StatusPagesCrawled, model.StatusDetected, model.StatusDead, model.StatusParked, model.StatusBlocked, model.StatusRedirectedUnrelated, model.StatusError}
	var parts []string
	for _, status := range order {
		if count := s.statuses[status]; count > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", status, thousands(count)))
		}
	}
	screen.line("  %s %s", screen.dim("crawl mix"), strings.Join(parts, " · "))
	screen.blank()
}

func (s *crawlScan) signalLevel(stats *signalStats) string {
	switch {
	case stats.hard > 0:
		return levelFail
	case stats.soft > 0:
		return levelWarn
	}
	return levelPass
}

var levelRank = map[string]int{levelFail: 0, levelWarn: 1, levelPass: 2}

func (s *crawlScan) renderSignals(screen *screen, options VerifyOptions) {
	names := s.signalNames(options)
	sort.SliceStable(names, func(i, j int) bool {
		a, b := s.signals[names[i]], s.signals[names[j]]
		if levelRank[s.signalLevel(a)] != levelRank[s.signalLevel(b)] {
			return levelRank[s.signalLevel(a)] < levelRank[s.signalLevel(b)]
		}
		return names[i] < names[j]
	})
	screen.line("  %s", screen.bold("Signals"))
	screen.line("  %s", screen.dim(pad("SIGNAL", 38)+pad("KIND", 7)+padLeft("VALUED", 8)+padLeft("SHARE", 7)+padLeft("NULL", 8)+padLeft("RULES", 7)+padLeft("HARD", 7)+padLeft("SOFT", 7)+"  STATUS"))
	counts := map[string]int{}
	for _, name := range names {
		stats := s.signals[name]
		level := s.signalLevel(stats)
		counts[level]++
		status := screen.status(level)
		if stats.valued == 0 && stats.hard == 0 && stats.soft == 0 {
			status = screen.dim("◌ IDLE")
		}
		screen.line("  %s%s%s%s%s%s%s%s  %s", pad(name, 38), screen.dim(pad(string(stats.kind), 7)), padLeft(thousands(stats.valued), 8), padLeft(share(stats.valued, s.detected), 7),
			padLeft(thousands(stats.nulls), 8), padLeft(fmt.Sprint(len(stats.ruleNames)), 7), colored(screen, stats.hard, padLeft(thousands(stats.hard), 7), screen.red), colored(screen, stats.soft, padLeft(thousands(stats.soft), 7), screen.yellow), status)
	}
	screen.blank()
	screen.line("  %s  %s  %s", screen.green(fmt.Sprintf("%d pass", counts[levelPass])), screen.yellow(fmt.Sprintf("%d warn", counts[levelWarn])), screen.red(fmt.Sprintf("%d fail", counts[levelFail])))
	screen.blank()
}

func colored(screen *screen, count int, text string, paint func(string) string) string {
	if count == 0 {
		return screen.dim(text)
	}
	return paint(text)
}

func (s *crawlScan) signalNames(options VerifyOptions) []string {
	var names []string
	for name := range s.signals {
		if options.Only == "" || options.Only == name {
			names = append(names, name)
		}
	}
	return names
}

func (s *crawlScan) ruleLevel(stats *ruleStats) string {
	checked := stats.verified + stats.unverified
	switch {
	case stats.unverified == 0:
		return levelPass
	case float64(stats.unverified)/float64(checked) <= 0.02:
		return levelWarn
	}
	return levelFail
}

func (s *crawlScan) renderRules(screen *screen, options VerifyOptions) {
	var names []string
	passed := 0
	for name, stats := range s.rules {
		if options.Only != "" && stats.attribute != options.Only {
			continue
		}
		if s.ruleLevel(stats) == levelPass {
			passed++
			if !options.AllRules {
				continue
			}
		}
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := s.rules[names[i]], s.rules[names[j]]
		if s.ruleLevel(a) != s.ruleLevel(b) {
			return levelRank[s.ruleLevel(a)] < levelRank[s.ruleLevel(b)]
		}
		if a.fires != b.fires {
			return a.fires > b.fires
		}
		return names[i] < names[j]
	})
	screen.line("  %s  %s", screen.bold("Rules"), screen.dim("each rule's matched trigger must appear in the crawled pages, links, headers or DNS"))
	if len(names) > 0 {
		screen.line("  %s", screen.dim(pad("RULE", 44)+pad("SIGNAL", 30)+padLeft("FIRES", 8)+padLeft("SITES", 8)+padLeft("SHARE", 7)+padLeft("VERIFIED", 10)+"  STATUS"))
	}
	for _, name := range names {
		stats := s.rules[name]
		checked := stats.verified + stats.unverified
		screen.line("  %s%s%s%s%s%s  %s", pad(shorten(name, 43), 44), screen.dim(pad(shorten(stats.attribute, 29), 30)), padLeft(thousands(stats.fires), 8), padLeft(thousands(stats.sites), 8),
			padLeft(share(stats.sites, s.detected), 7), padLeft(share(stats.verified, checked), 10), screen.status(s.ruleLevel(stats)))
	}
	line := fmt.Sprintf("%d rules fired, %d verified clean", s.countRules(options), passed)
	if !options.AllRules && passed > 0 {
		line += " (hidden, use --rules to list them)"
	}
	screen.line("\n  %s\n", screen.dim(line))
}

func (s *crawlScan) countRules(options VerifyOptions) int {
	total := 0
	for _, stats := range s.rules {
		if options.Only == "" || options.Only == stats.attribute {
			total++
		}
	}
	return total
}

func (s *crawlScan) renderFailures(screen *screen, options VerifyOptions) {
	var groups []*group
	for _, entry := range s.groups {
		if options.Only == "" || options.Only == entry.attribute {
			groups = append(groups, entry)
		}
	}
	if len(groups) == 0 {
		screen.line("  %s\n", screen.green("✔ no failing checks"))
		return
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].hard != groups[j].hard {
			return groups[i].hard
		}
		if groups[i].count != groups[j].count {
			return groups[i].count > groups[j].count
		}
		return groups[i].attribute+groups[i].rule < groups[j].attribute+groups[j].rule
	})
	screen.line("  %s", screen.bold("Failing checks"))
	shown := groups
	if len(shown) > maxFailureGroups && options.Only == "" {
		shown = shown[:maxFailureGroups]
	}
	for _, entry := range shown {
		mark := screen.red("✘")
		if !entry.hard {
			mark = screen.yellow("▲")
		}
		where := entry.attribute
		if entry.rule != "" {
			where += " · " + entry.rule
		}
		screen.line("\n  %s %s %s  %s", mark, screen.bold(entry.check), where, screen.dim(fmt.Sprintf("×%s", thousands(entry.count))))
		for _, sample := range entry.examples {
			screen.line("      %s %s", screen.dim(pad(shorten(strings.TrimPrefix(strings.TrimPrefix(sample.site, "https://"), "http://"), 34), 35)), shorten(sample.detail, 90))
		}
	}
	if len(shown) < len(groups) {
		screen.line("\n  %s", screen.dim(fmt.Sprintf("…and %d more groups, narrow with --only SIGNAL", len(groups)-len(shown))))
	}
	screen.blank()
}

func (s *crawlScan) renderStability(screen *screen) {
	checked := s.stable + s.unstable
	if checked == 0 {
		return
	}
	if s.unstable == 0 {
		screen.line("  %s detector gives identical values and evidence on a second run (%s sites rechecked)", screen.green("✔"), thousands(checked))
		return
	}
	screen.line("  %s %d of %d rechecked sites changed between two runs", screen.red("✘"), s.unstable, checked)
}
