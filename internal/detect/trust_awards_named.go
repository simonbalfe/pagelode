package detect

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	countToken       = regexp.MustCompile(`^\d{1,3}$`)
	fieldSpans       = regexp.MustCompile(`\S+`)
	namedAwardAnchor = regexp.MustCompile(`\b(awards?|of the year)\b`)
	namedWinnerLead  = regexp.MustCompile(`\b(winners?|finalists?|semi-?finalists?|runners?-up)\s+(of|at|in)\s+(the\s+)?`)
	namedAwardYear   = regexp.MustCompile(`^[\s,(\-]*((19|20)\d\d)\b`)
	namedAwardWinner = regexp.MustCompile(`^(-\pL|[\s-]*winning\b)`)
	namedPersonCue   = regexp.MustCompile(`\b(he|she|his|her|him)\b`)
	namedGluedYear   = regexp.MustCompile(`\pL{3}(19|20)\d\d|(19|20)\d\d\pL{3}`)
	namedTitleEdge   = `"'“”‘’()[]{}*_#|:;,.!?`

	namedTitleStops   = wordSet("a", "an", "the", "our", "we", "you", "your", "their", "its", "his", "her", "this", "that", "these", "those", "is", "are", "was", "were", "be", "been", "has", "have", "had", "will", "can", "won", "win", "wins", "winner", "winners", "received", "receive", "awarded", "recipient", "recipients", "honored", "honoured", "named", "recognized", "recognised", "selected", "earned", "proud", "by", "from", "with", "as", "to", "or", "than", "any", "no", "every", "each", "more", "many", "multiple", "several", "numerous", "various", "other", "some", "all", "multi", "also", "header", "footer", "jury", "juryen", "judge", "judges", "judging", "recognitions", "nominated", "finalist", "finalists", "semifinalist", "semi-finalist", "numerous", "mit", "dem", "den", "unter", "anderem", "avec", "con", "el", "le", "les", "un", "une", "ein", "eine")
	namedMedalColours = wordSet("golden", "gold", "silver", "bronze", "other", "more")
	namedCountWords   = wordSet("one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten")
	namedWeakTitles   = wordSet("year", "annual", "state", "national", "international", "local", "regional", "industry", "company", "business", "customer", "service", "quality", "best", "top", "previous", "past", "recent", "latest", "special", "prestigious")
	namedTitleLinks   = wordSet("of", "and", "for", "the", "in", "at", "on", "&", "de", "du", "la", "des", "del")
	namedAwardOwner   = wordSet("employee", "employees", "teacher", "student", "player", "volunteer", "member", "associate", "driver", "customer", "staff", "agent", "month", "week", "coach", "expert", "lawyer", "attorney", "advocate", "analyst", "chef", "doctor", "dentist", "realtor", "broker", "ceo", "cfo", "cto", "founder")
	namedPersonAward  = wordSet("student", "students", "scholar", "scholars", "scholarship", "coach", "player", "players", "teacher", "athlete", "alumni", "alumnus", "volunteer", "employee", "employees")
	namedCalendarLead = wordSet("last", "next", "final", "busiest", "end", "rest")
	namedCalendarNoun = wordSet("time", "times", "event", "events", "night", "nights", "day", "days", "season", "seasons", "moment", "moments", "party", "parties", "weekend", "weekends", "holiday", "holidays", "week", "month", "months", "part", "highlight", "highlights", "celebration", "celebrations", "occasion")
	namedImageWords   = wordSet("badge", "badges", "logo", "logos", "icon", "image", "img", "banner", "seal")
)

func wordSet(items ...string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, item := range items {
		set[item] = true
	}
	return set
}

type namedAward struct {
	start, end int
	name       string
}

func namedAwards(text string, brand string) []namedAward {
	var found []namedAward
	for _, location := range namedAwardAnchor.FindAllStringIndex(text, -1) {
		if award, ok := namedAwardAt(text, location[0], location[1], brand); ok {
			found = append(found, award)
		}
	}
	for _, location := range namedWinnerLead.FindAllStringIndex(text, -1) {
		if award, ok := namedWinnerAt(text, location[1]); ok {
			found = append(found, award)
		}
	}
	return found
}

func namedAwardAt(text string, start int, end int, brand string) (namedAward, bool) {
	ofTheYear := text[start:end] == "of the year"
	if !ofTheYear && namedAwardWinner.MatchString(text[end:min(end+12, len(text))]) {
		return namedAward{}, false
	}
	title, begin := titleBefore(text, start)
	if len(title) == 0 {
		return namedAward{}, false
	}
	if ofTheYear && (namedAwardOwner[title[len(title)-1]] || namedCalendarLead[title[0]] || namedCalendarNoun[title[len(title)-1]]) || anyWord(title, namedImageWords) || anyWord(title, namedPersonAward) || ownProgram(title, brand) || personalAward(text, begin) {
		return namedAward{}, false
	}
	name := strings.Join(title, " ")
	yearAfter := ""
	if match := namedAwardYear.FindStringSubmatch(text[end:min(end+16, len(text))]); match != nil {
		yearAfter = match[1]
	}
	if text[start:end] == "awards" && yearAfter == "" && !awardYear.MatchString(name) && !yearInClauseAfter(text, end) {
		return namedAward{}, false
	}
	if len(title) < 2 && !awardYear.MatchString(name) {
		return namedAward{}, false
	}
	if weakOnly(title) {
		return namedAward{}, false
	}
	name += " " + text[start:end]
	if yearAfter != "" && !awardYear.MatchString(name) {
		name += " " + yearAfter
	}
	return namedAward{start: begin, end: end, name: name}, true
}

func ownProgram(title []string, brand string) bool {
	if len(brand) < 2 {
		return false
	}
	for _, token := range title {
		if token == brand || len(brand) >= 4 && strings.HasPrefix(token, brand) {
			return true
		}
	}
	return spellsBrand(title, strings.ReplaceAll(brand, "-", ""))
}

func spellsBrand(title []string, brand string) bool {
	for i := range title {
		joined := ""
		for _, token := range title[i:] {
			joined += token
			if joined == brand {
				return true
			}
			if !strings.HasPrefix(brand, joined) {
				break
			}
		}
	}
	return false
}

func anyWord(tokens []string, set map[string]bool) bool {
	for _, token := range tokens {
		if set[token] {
			return true
		}
	}
	return false
}

func junkToken(bare string) bool {
	letter := strings.IndexFunc(bare, unicode.IsLetter) >= 0
	digit := strings.IndexFunc(bare, unicode.IsDigit) >= 0
	if !letter && !digit {
		return bare != "&" && bare != "+"
	}
	return letter && digit && (len(bare) >= 16 || namedGluedYear.MatchString(bare))
}

func dedupeNamedAwards(names []string) []string {
	names = dedupeStrings(names)
	var kept []string
	for _, name := range names {
		if !redundantAward(name, names) {
			kept = append(kept, name)
		}
	}
	return kept
}

func redundantAward(name string, names []string) bool {
	for _, other := range names {
		switch {
		case other == name:
		case strings.Contains(name, other) && !onlyYear(strings.Replace(name, other, "", 1)):
			return true
		case strings.Contains(other, name) && onlyYear(strings.Replace(other, name, "", 1)):
			return true
		}
	}
	return false
}

func onlyYear(rest string) bool {
	rest = strings.TrimSpace(rest)
	return len(rest) == 4 && awardYear.MatchString(rest)
}

func namedWinnerAt(text string, from int) (namedAward, bool) {
	if personalAward(text, from) {
		return namedAward{}, false
	}
	var title []string
	var ends []int
	end := from
	for _, field := range strings.Fields(text[from:min(from+90, len(text))]) {
		field = strings.TrimRight(field, `\`)
		bare := strings.Trim(field, namedTitleEdge)
		if bare == "" || namedTitleStops[bare] || strings.HasPrefix(field, "(") || strings.ContainsAny(field, "[]") || junkToken(bare) || len(title) == 7 {
			break
		}
		title = append(title, strings.Trim(field, `"'“”‘’`))
		end += strings.Index(text[end:], field) + len(field)
		ends = append(ends, end)
		if strings.ContainsAny(field[len(field)-1:], ",.;:!?)") {
			break
		}
	}
	for len(title) > 0 && namedTitleLinks[title[len(title)-1]] {
		title, ends = title[:len(title)-1], ends[:len(ends)-1]
	}
	name := strings.Join(title, " ")
	if len(title) < 2 || !awardYear.MatchString(name) {
		return namedAward{}, false
	}
	return namedAward{start: from, end: ends[len(ends)-1], name: strings.TrimRight(name, namedTitleEdge)}, true
}

func titleBefore(text string, end int) ([]string, int) {
	from := max(end-120, 0)
	window := text[from:end]
	spans := fieldSpans.FindAllStringIndex(window, -1)
	if from > 0 && len(spans) > 0 {
		spans = spans[1:]
	}
	var picked []string
	begin := end
	for i := len(spans) - 1; i >= 0 && len(picked) < 7; i-- {
		field := window[spans[i][0]:spans[i][1]]
		bare := strings.Trim(field, namedTitleEdge)
		if bare == "" {
			if len(picked) == 0 && strings.Trim(field, `"'“”‘’`) == "" {
				continue
			}
			break
		}
		if strings.ContainsAny(field, "[]/") || junkToken(bare) {
			break
		}
		if i < len(spans)-1 && strings.ContainsAny(field[len(field)-1:], ",.;:!?)|") {
			break
		}
		if namedTitleStops[bare] || len(picked) == 0 && namedCountWords[bare] || bare == "award" || bare == "awards" {
			break
		}
		picked = append(picked, bare)
		begin = from + spans[i][0]
	}
	for left, right := 0, len(picked)-1; left < right; left, right = left+1, right-1 {
		picked[left], picked[right] = picked[right], picked[left]
	}
	if len(picked) > 0 && countToken.MatchString(picked[0]) {
		picked = picked[1:]
		if len(picked) > 0 && namedMedalColours[picked[0]] {
			picked = picked[1:]
		}
	}
	for len(picked) > 0 && namedTitleLinks[picked[0]] {
		begin += strings.Index(text[begin:end], picked[0]) + len(picked[0])
		picked = picked[1:]
	}
	if len(picked) == 0 || !hasWord(picked) || len(picked) == 1 && namedWeakTitles[picked[0]] {
		return nil, end
	}
	return picked, begin
}

func hasWord(tokens []string) bool {
	for _, token := range tokens {
		if len([]rune(token)) >= 3 && strings.IndexFunc(token, unicode.IsLetter) >= 0 {
			return true
		}
	}
	return false
}

func personalAward(text string, begin int) bool {
	return namedPersonCue.MatchString(sentenceBefore(text, begin))
}

func sentenceBefore(text string, begin int) string {
	window := text[max(begin-160, 0):begin]
	if cut := strings.LastIndexAny(window, ".!?"); cut >= 0 {
		window = window[cut+1:]
	}
	return window
}

func yearInClauseAfter(text string, end int) bool {
	window := text[end:min(end+30, len(text))]
	if cut := strings.IndexAny(window, ".;!?|[]\n"); cut >= 0 {
		window = window[:cut]
	}
	return awardYear.MatchString(window)
}

func weakOnly(title []string) bool {
	for _, token := range title {
		if !namedWeakTitles[token] && !namedTitleLinks[token] && !awardYear.MatchString(token) {
			return false
		}
	}
	return true
}
