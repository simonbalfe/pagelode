package detect

import (
	"regexp"
	"sort"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

type awardRule struct {
	Name    string
	Pattern gatedRegexp
}

const dictionaryContext = 40

var awardRules = []awardRule{
	{"Inc. 5000", gated(`\binc\.?\s*5000\b`)},
	{"LinkedIn Top Startups", gated(`\blinkedin('s)?\s+top\s+startups?\b`)},
	{"Deloitte Technology Fast 500", gated(`\b(deloitte('s)?\s+)?(technology\s+)?fast\s+500\b`)},
	{"Deloitte Technology Fast 50", gated(`\b(deloitte('s)?\s+(technology\s+)?|technology\s+)fast\s+50\b`)},
	{"Forbes Cloud 100", gated(`\bforbes('s)?\s+cloud\s+100\b`)},
	{"Forbes AI 50", gated(`\bforbes('s)?\s+ai\s+50\b`)},
	{"Forbes Best Startup Employers", gated(`\bforbes('s)?\s+(america's\s+)?best\s+startup\s+employers?\b`)},
	{"Great Place to Work", gated(`\bgreat\s+place\s+to\s+work[®™]|\bgreat\s+place\s+to\s+work[\s-]+(certified|certification|institute|award|ranking|list)\b|\b(certified|named|ranked|recognized|recognised)\s+(as\s+)?(a\s+|one\s+of\s+the\s+)?(\S+\s+){0,2}great\s+place\s+to\s+work\b|\bgptw\b`)},
	{"Built In Best Places to Work", gated(`\bbuilt\s?in('s)?\s+(\S+\s+){0,2}best\s+places?\s+to\s+work\b`)},
	{"Best Places to Work", gated(`\bbest\s+places?\s+to\s+work\b`)},
	{"Gartner Magic Quadrant", gated(`\bgartner\S{0,2}\s+magic\s+quadrant\b`)},
	{"Forrester Wave", gated(`\bforrester\S{0,2}\s+wave\b`)},
	{"G2 Momentum Leader", gated(`\bg2\s+(\S+\s+){0,3}momentum\s+leader\b`)},
	{"G2 High Performer", gated(`\bg2\s+(\S+\s+){0,3}high\s+performer\b`)},
	{"G2 Leader", gated(`\bg2\s+(\S+\s+){0,3}leader\b`)},
	{"Fast Company Most Innovative Companies", gated(`\bfast\s+company('s)?\s+(\S+\s+){0,2}most\s+innovative\b`)},
	{"CB Insights AI 100", gated(`\bcb\s+insights('s)?\s+ai\s+100\b`)},
	{"Stevie Award", gated(`\bstevie\S{0,2}\s+awards?\b`)},
}

var (
	awardYear      = regexp.MustCompile(`\b(19[5-9]\d|20\d\d)\b`)
	awardBadgeSkip = regexp.MustCompile(`\b(jury|juryen|judges?|judging|nominat\w*|nominee|shortlist\w*|powered by|sponsor\w*|semi-?finale?s?|finale|mega event|grant issued)\b|\b(mr|mrs|ms|dr|prof)\.\s`)
	awardBadgeCue  = regexp.MustCompile(`\b(awards?|winners?|won|honou?ree|finalists?|gold|silver|bronze|ranked|ranking|best|top)\b`)
	g2Badge        = regexp.MustCompile(`\bg2(crowd)?\b`)
	g2BadgeKind    = []struct {
		Name    string
		Pattern *regexp.Regexp
	}{
		{"G2 Momentum Leader", regexp.MustCompile(`\bmomentum\s?leader\b`)},
		{"G2 High Performer", regexp.MustCompile(`\bhigh\s?performer\b`)},
		{"G2 Leader", regexp.MustCompile(`\bleader\b`)},
	}
)

type awardHit struct {
	start, end int
	name       string
}

type awardScan struct {
	brand    string
	awards   []string
	proofs   []model.Proof
	badgeHit bool
}

func detectAwards(snapshot model.Snapshot, findings *Findings) {
	scan := awardScan{brand: companyLabel(companyDomain(snapshot))}
	for _, page := range sitePages(snapshot, model.PageHome, model.PageAbout) {
		if page.PageType == model.PageTeam {
			continue
		}
		scan.text(pageText(page), foldedPageText(page), pageURL(page))
		scan.lines(page)
		for _, item := range badges(page) {
			scan.badge(item, pageURL(page))
		}
	}
	if awards := dedupeNamedAwards(scan.awards); len(awards) > 0 {
		method := model.MethodText
		if scan.badgeHit {
			method = model.MethodCode
		}
		findings.Set(Finding{Attribute: "awards", Value: awards, Confidence: model.ConfidenceHigh, Method: method, Evidence: scan.proofs})
	}
}

func (s *awardScan) text(text string, folded string, url string) {
	for _, hit := range awardHits(text, folded, false) {
		year := yearNear(text, hit.start, hit.end)
		if year == "" {
			continue
		}
		s.awards = append(s.awards, hit.name+" "+year)
		s.proofs = append(s.proofs, proof("awards.dictionary", url, snippet(text, hit.start, hit.end), text[hit.start:hit.end]))
	}
}

func (s *awardScan) badge(item badge, url string) {
	if awardBadgeSkip.MatchString(item.Text) {
		return
	}
	description := "badge: " + item.Text + " " + item.Src
	if hits := awardHits(item.Text, textmatch.Fold(item.Text), true); len(hits) > 0 {
		evidence := proof("awards.badge", url, description, item.Text[hits[0].start:hits[0].end])
		for _, hit := range hits {
			s.awards = append(s.awards, hit.nameWithYear(item.Text))
		}
		s.proofs = append(s.proofs, evidence)
		s.badgeHit = true
		return
	}
	if named := namedAwards(badgeLabel(item), s.brand); len(named) > 0 {
		for _, award := range named {
			s.awards = append(s.awards, award.name)
		}
		s.proofs = append(s.proofs, proof("awards.named_badge", url, description, named[0].name))
		s.badgeHit = true
		return
	}
	if !g2Badge.MatchString(item.Text) && !strings.Contains(item.Src, "g2crowd") {
		return
	}
	for _, kind := range g2BadgeKind {
		if !kind.Pattern.MatchString(item.Text) {
			continue
		}
		name := kind.Name
		if year := awardYear.FindString(item.Text); year != "" {
			name += " " + year
		}
		s.awards = append(s.awards, name)
		s.proofs = append(s.proofs, proof("awards.g2_badge", url, description, kind.Pattern.FindString(item.Text)))
		s.badgeHit = true
		return
	}
}

func badgeLabel(item badge) string {
	stem := normalize(badgeSeparators.ReplaceAllString(fileStem(item.Src), " "))
	return strings.TrimSpace(strings.TrimSuffix(item.Text, stem))
}

func (hit awardHit) nameWithYear(text string) string {
	if year := yearNear(text, hit.start, hit.end); year != "" {
		return hit.name + " " + year
	}
	return hit.name
}

func awardHits(text string, folded string, badge bool) []awardHit {
	hits := listedAwardHits(text, badge)
	if !badge {
		hits = withDictionaryContext(text, hits)
	}
	for _, rule := range awardRules {
		if !rule.Pattern.gate.MayMatch(folded) {
			continue
		}
		for _, location := range rule.Pattern.FindAllStringIndex(text, -1) {
			hits = append(hits, awardHit{location[0], location[1], rule.Name})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].start != hits[j].start {
			return hits[i].start < hits[j].start
		}
		return hits[i].end-hits[i].start > hits[j].end-hits[j].start
	})
	var kept []awardHit
	for _, hit := range hits {
		overlaps := false
		for _, other := range kept {
			if hit.start < other.end && other.start < hit.end {
				overlaps = true
				break
			}
		}
		if !overlaps {
			kept = append(kept, hit)
		}
	}
	return kept
}

func yearNear(text string, start int, end int) string {
	from, to := max(start-30, 0), min(end+30, len(text))
	best, distance := "", -1
	for _, location := range awardYear.FindAllStringIndex(text[from:to], -1) {
		s, e := location[0]+from, location[1]+from
		gap := 0
		if e <= start {
			gap = start - e
		} else if s >= end {
			gap = s - end
		}
		if gap > 30 {
			continue
		}
		if distance < 0 || gap < distance {
			best, distance = text[s:e], gap
		}
	}
	return best
}

func withDictionaryContext(text string, hits []awardHit) []awardHit {
	var kept []awardHit
	for _, hit := range hits {
		if rule, ok := dictionaryRule(hit.name); ok && strings.Join(awardTokens(text[hit.start:hit.end]), " ") == strings.Join(awardTokens(hit.name), " ") {
			window := text[max(hit.start-dictionaryContext, 0):min(hit.end+dictionaryContext, len(text))]
			if !rule.Pattern.MatchString(window) {
				continue
			}
		}
		kept = append(kept, hit)
	}
	return kept
}

func dictionaryRule(name string) (awardRule, bool) {
	for _, rule := range awardRules {
		if strings.EqualFold(rule.Name, name) {
			return rule, true
		}
	}
	return awardRule{}, false
}
