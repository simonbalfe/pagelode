package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxCompetitorNames  = 50
	minAlternativePages = 2
)

var (
	comparisonStrongRoots = map[string]bool{"vs": true, "versus": true, "alternatives": true}
	comparisonHubRoots    = map[string]bool{"compare": true, "comparison": true, "comparisons": true}
	comparisonSplit       = regexp.MustCompile(`-(?:vs|versus)-`)
	comparisonAlternative = regexp.MustCompile(`^(?:(?:best|top|free|\d+)-)*(.+?)-alternatives?$|^alternatives?-to-(.+)$`)
	comparisonPrefix      = regexp.MustCompile(`^(?:vs|versus|compare|alternatives?-to)-`)
	comparisonSuffix      = regexp.MustCompile(`-(?:comparison|compared|review|reviews)$`)
	comparisonFileExt     = regexp.MustCompile(`\.(?:html?|php|aspx?)$`)
	comparisonIntent      = regexp.MustCompile(`(?i)alternativ|compar|\bvs\b|versus`)
	comparisonArticles    = map[string]bool{"blog": true, "blogs": true, "news": true, "article": true, "articles": true, "post": true, "posts": true, "insights": true, "stories": true, "academy": true, "guide": true, "guides": true, "resources": true, "learn": true, "tag": true, "tags": true, "category": true}
	comparisonNoise       = map[string]bool{
		"us": true, "them": true, "you": true, "other": true, "others": true, "competitors": true, "competitor": true, "competition": true,
		"all": true, "index": true, "page": true, "pricing": true, "features": true, "vs": true, "versus": true, "alternatives": true,
		"alternative": true, "compare": true, "comparison": true, "best": true, "top": true, "free": true, "tools": true, "add": true,
		"about": true, "contact": true, "services": true, "shop": true, "home": true, "blog": true, "news": true, "products": true, "careers": true, "team": true,
	}
	comparisonFiller   = map[string]bool{"your": true, "other": true, "others": true, "the": true}
	comparisonTrailers = map[string]bool{
		"plan": true, "plans": true, "guide": true, "guides": true, "pricing": true, "page": true, "pages": true,
		"developer": true, "developers": true, "cost": true, "costs": true, "tier": true, "tiers": true,
	}
	comparisonFragmentWords   = map[string]bool{"on": true, "to": true, "in": true, "with": true, "how": true, "what": true, "why": true, "is": true, "are": true, "best": true}
	comparisonBrandSuffixes   = map[string]bool{"ai": true, "app": true, "hq": true, "io": true, "co": true, "com": true}
	comparisonProductFeatures = map[string]bool{"futures": true, "staking": true, "earn": true, "margin": true, "lending": true}
	comparisonCategoryWords   = map[string]bool{
		"product": true, "products": true, "web": true, "mobile": true, "live": true, "chat": true, "logging": true, "logs": true,
		"analytics": true, "monitoring": true, "observability": true, "spreadsheet": true, "spreadsheets": true, "tool": true,
		"software": true, "platform": true, "platforms": true, "solutions": true, "teams": true, "email": true, "time": true,
		"on": true, "to": true, "for": true, "and": true, "in": true, "of": true, "a": true, "an": true,
		"wood": true, "wooden": true, "plastic": true, "steel": true, "metal": true, "aluminum": true, "aluminium": true, "paper": true, "cardboard": true,
		"glass": true, "concrete": true, "leather": true, "pallet": true, "pallets": true, "dairy": true, "meat": true, "sugar": true, "cotton": true,
	}
)

type comparisonHit struct {
	rule       string
	matched    string
	names      []string
	confidence model.Confidence
	pending    bool
}

func (inv inventory) comparisonPages() {
	brand := companyLabel(inv.domain)
	pages := &tally{}
	names := &listTally{}
	var alternatives []comparisonCandidate
	for _, link := range inv.snapshot.Links {
		if !ownLink(link, inv.domain) || contactLink(link) {
			continue
		}
		hit, ok := comparisonMatch(linkPath(linkURL(link)), linkAnchor(link), brand)
		switch {
		case !ok:
		case hit.pending:
			alternatives = append(alternatives, comparisonCandidate{link: link, hit: hit})
		default:
			recordComparison(pages, names, link, hit)
		}
	}
	if distinctCandidates(alternatives) >= minAlternativePages {
		for _, candidate := range alternatives {
			recordComparison(pages, names, candidate.link, candidate.hit)
		}
	}
	pages.set(inv.findings, "has_comparison_pages")
	names.set(inv.findings, "competitor_names")
}

type comparisonCandidate struct {
	link model.Link
	hit  comparisonHit
}

func distinctCandidates(candidates []comparisonCandidate) int {
	seen := map[string]bool{}
	for _, candidate := range candidates {
		seen[linkURL(candidate.link)] = true
	}
	return len(seen)
}

func recordComparison(pages *tally, names *listTally, link model.Link, hit comparisonHit) {
	evidence := linkProof(link, hit.rule, hit.matched)
	pages.add(hit.confidence, model.MethodLink, evidence)
	for _, name := range hit.names {
		if len(names.values) < maxCompetitorNames {
			names.add(name, hit.confidence, model.MethodLink, evidence)
		}
	}
}

func comparisonMatch(path string, anchor string, brand string) (comparisonHit, bool) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) > 1 && !comparisonStrongRoots[segments[0]] && !comparisonHubRoots[segments[0]] && localePrefix.MatchString("/"+segments[0]+"/") {
		segments = segments[1:]
	}
	if segments[0] == "" {
		return comparisonHit{}, false
	}
	root := segments[0]
	last := comparisonFileExt.ReplaceAllString(segments[len(segments)-1], "")
	switch {
	case comparisonStrongRoots[root]:
		return comparisonRootMatch(segments, anchor, brand)
	case comparisonHubRoots[root] && len(segments) > 1:
		return comparisonHubMatch(root, last, brand)
	case comparisonArticleFolder(segments):
		return comparisonVersusMatch(last, brand)
	}
	if hit, ok := comparisonVersusMatch(last, brand); ok {
		return hit, true
	}
	return comparisonAlternativeMatch(last, brand)
}

func comparisonRootMatch(segments []string, anchor string, brand string) (comparisonHit, bool) {
	hit := comparisonHit{rule: "comparison.root_path", matched: "/" + segments[0], confidence: model.ConfidenceHigh}
	if len(segments) > 1 {
		slug := comparisonFileExt.ReplaceAllString(segments[1], "")
		if !versusHasOwnSide(slug, brand) {
			return comparisonHit{}, false
		}
		hit.names = comparisonNames(slug, brand)
		return hit, len(hit.names) > 0
	}
	hit.confidence = model.ConfidenceMedium
	return hit, comparisonIntent.MatchString(anchor)
}

func comparisonHubMatch(root string, slug string, brand string) (comparisonHit, bool) {
	if !comparisonSplit.MatchString(slug) && !comparisonAlternative.MatchString(slug) || !versusHasOwnSide(slug, brand) {
		return comparisonHit{}, false
	}
	names := comparisonNames(slug, brand)
	return comparisonHit{rule: "comparison.hub_path", matched: "/" + root, names: names, confidence: model.ConfidenceHigh}, len(names) > 0
}

func comparisonVersusMatch(slug string, brand string) (comparisonHit, bool) {
	slug = comparisonSuffix.ReplaceAllString(slug, "")
	if !comparisonSplit.MatchString(slug) || !versusHasOwnSide(slug, brand) {
		return comparisonHit{}, false
	}
	names := comparisonNames(slug, brand)
	return comparisonHit{rule: "comparison.slug_versus", matched: slug, names: names, confidence: model.ConfidenceHigh}, len(names) > 0
}

func comparisonAlternativeMatch(slug string, brand string) (comparisonHit, bool) {
	if !comparisonAlternative.MatchString(slug) {
		return comparisonHit{}, false
	}
	names := comparisonNames(slug, brand)
	if len(names) == 0 {
		return comparisonHit{}, false
	}
	return comparisonHit{rule: "comparison.slug_alternative", matched: slug, names: names, confidence: model.ConfidenceMedium, pending: true}, true
}

func comparisonArticleFolder(segments []string) bool {
	return len(segments) > 1 && comparisonArticles[segments[0]]
}

func comparisonNames(slug string, brand string) []string {
	slug = comparisonSuffix.ReplaceAllString(comparisonPrefix.ReplaceAllString(slug, ""), "")
	var candidates []string
	if comparisonSplit.MatchString(slug) {
		candidates = comparisonSplit.Split(slug, -1)
	} else if parts := comparisonAlternative.FindStringSubmatch(slug); parts != nil {
		candidates = parts[1:]
	} else {
		candidates = []string{slug}
	}
	var names []string
	for _, candidate := range candidates {
		name := trimProductFeature(strings.TrimSpace(strings.ReplaceAll(strings.Trim(candidate, "-"), "-", " ")))
		if validCompetitorName(name, brand) {
			names = append(names, name)
		}
	}
	return names
}

func trimProductFeature(name string) string {
	words := strings.Fields(name)
	if len(words) > 1 && comparisonProductFeatures[words[len(words)-1]] {
		return strings.Join(words[:len(words)-1], " ")
	}
	return name
}

func validCompetitorName(name string, brand string) bool {
	words := strings.Fields(name)
	if len(name) < 2 || len(name) > 40 || len(words) > 4 || comparisonNoise[name] || comparisonFiller[words[0]] || mentionsBrand(name, brand) || sentenceFragment(words) {
		return false
	}
	return strings.Trim(name, "0123456789 ") != "" && !genericCompetitorName(words)
}

func sentenceFragment(words []string) bool {
	for _, word := range words[1:] {
		if comparisonFragmentWords[word] {
			return true
		}
	}
	return false
}

func genericCompetitorName(words []string) bool {
	if comparisonTrailers[words[len(words)-1]] {
		return true
	}
	for _, word := range words {
		if !comparisonCategoryWords[word] {
			return false
		}
	}
	return true
}

func versusHasOwnSide(slug string, brand string) bool {
	slug = comparisonSuffix.ReplaceAllString(comparisonPrefix.ReplaceAllString(slug, ""), "")
	if !comparisonSplit.MatchString(slug) {
		return true
	}
	for _, side := range comparisonSplit.Split(slug, -1) {
		if ownBrand(side, brand) {
			return true
		}
	}
	return false
}

func ownBrand(side string, brand string) bool {
	side = strings.ReplaceAll(side, "-", "")
	if len(brand) < 3 || len(side) < 3 {
		return false
	}
	if side == brand {
		return true
	}
	for suffix := range comparisonBrandSuffixes {
		if side == brand+suffix || brand == side+suffix {
			return true
		}
	}
	return false
}

func mentionsBrand(text string, brand string) bool {
	return len(brand) >= 3 && strings.Contains(strings.ReplaceAll(text, " ", ""), brand)
}
