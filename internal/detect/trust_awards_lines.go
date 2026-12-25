package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

const (
	maxAwardLine      = 140
	maxAwardLinePipes = 1
)

var awardLineMonth = regexp.MustCompile(`\b(january|february|march|april|may|june|july|august|september|october|november|december)\b|©`)

var awardLinePerson = regexp.MustCompile(`\b(expert|lawyer|attorney|advocate|analyst|chef|doctor|dentist|realtor|broker|ceo|cfo|cto|founder)s? of the year\b`)

func (s *awardScan) lines(page model.Page) {
	seen := map[string]bool{}
	for _, raw := range strings.Split(page.Markdown, "\n") {
		line := normalize(strings.TrimLeft(raw, "#-*>|. \t"))
		if line == "" || len(line) > maxAwardLine || strings.Count(line, "|") > maxAwardLinePipes || strings.Contains(line, "[img:") || strings.Contains(line, "](") || awardBadgeSkip.MatchString(line) || awardLinePerson.MatchString(line) {
			continue
		}
		for _, award := range namedAwards(line, s.brand) {
			if !awardYear.MatchString(award.name) || awardLineMonth.MatchString(award.name) || len(awardHits(award.name, textmatch.Fold(award.name), true)) > 0 || seen[award.name] {
				continue
			}
			seen[award.name] = true
			s.awards = append(s.awards, award.name)
			s.proofs = append(s.proofs, proof("awards.named_line", pageURL(page), line, award.name))
		}
	}
}
