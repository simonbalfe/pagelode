package detect

import (
	_ "embed"
	"encoding/csv"
	"regexp"
	"strings"
)

//go:embed award_terms.csv
var awardTermsCSV string

type listedAward struct {
	tokens    []string
	name      string
	badgeOnly bool
	oneWord   bool
}

var (
	awardToken            = regexp.MustCompile(`[\p{L}\p{N}]+`)
	listedAwards          = loadListedAwards(awardTermsCSV)
	genericAwardPhrasings = wordSet("five star", "four star", "top 500", "top employers", "growth list", "grand award", "beauty award", "trust award", "e award", "people love us", "editors choice", "customers choice", "employees choice", "top internships", "best managed company", "global excellence award", "workplace excellence award", "cx award", "cx awards", "top ranking performers", "vip access", "guest favourite", "corporate inclusion index", "most wired", "a superior", "gold medalist rating", "best estimated roi", "front runners")
	awardAudienceAt       = wordSet("companies", "company", "clients", "client", "customers", "customer", "brands", "businesses", "firms", "organizations", "organisations", "enterprises", "accounts", "partners", "retailers", "teams", "corporations")
)

func loadListedAwards(raw string) map[string][]listedAward {
	rows, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil || len(rows) == 0 {
		panic("detect: award_terms.csv: " + errText(err))
	}
	column := map[string]int{}
	for i, name := range rows[0] {
		column[name] = i
	}
	index := map[string][]listedAward{}
	seen := map[string]bool{}
	for _, row := range rows[1:] {
		name := strings.TrimSpace(row[column["search_term"]])
		phrasings := append([]string{name}, strings.Split(row[column["alternate_phrasings"]], "|")...)
		needsContext := strings.TrimSpace(row[column["common_phrase_needs_context"]]) == "yes"
		for i, phrasing := range phrasings {
			tokens := awardTokens(phrasing)
			key := strings.Join(tokens, " ")
			if len(tokens) == 0 || seen[key] || i > 0 && genericAwardPhrasings[key] {
				continue
			}
			seen[key] = true
			index[tokens[0]] = append(index[tokens[0]], listedAward{tokens: tokens, name: name, badgeOnly: needsContext || len(tokens) == 1, oneWord: len(tokens) == 1})
		}
	}
	return index
}

func errText(err error) string {
	if err == nil {
		return "empty"
	}
	return err.Error()
}

func awardTokens(text string) []string {
	return strings.Fields(strings.ToLower(strings.Join(awardToken.FindAllString(text, -1), " ")))
}

func listedAwardHits(text string, badge bool) []awardHit {
	spans := awardToken.FindAllStringIndex(text, -1)
	tokens := make([]string, len(spans))
	for i, span := range spans {
		tokens[i] = strings.ToLower(text[span[0]:span[1]])
	}
	var hits []awardHit
	for i, token := range tokens {
		best := -1
		var picked listedAward
		for _, award := range listedAwards[token] {
			if len(award.tokens) <= best || award.badgeOnly && !badge || !tokensAt(tokens, i, award.tokens) {
				continue
			}
			best, picked = len(award.tokens), award
		}
		if best < 0 || picked.oneWord && !awardBadgeCue.MatchString(text) {
			continue
		}
		last := i + best - 1
		if last+1 < len(tokens) && awardAudienceAt[tokens[last+1]] {
			continue
		}
		hits = append(hits, awardHit{start: spans[i][0], end: spans[last][1], name: picked.name})
	}
	return hits
}

func tokensAt(tokens []string, at int, want []string) bool {
	if at+len(want) > len(tokens) {
		return false
	}
	for j, token := range want {
		if tokens[at+j] != token {
			return false
		}
	}
	return true
}
