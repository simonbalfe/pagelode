package detect

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

const storyCardSelector = "article, [class*=card], [class*=portfolio-item], [class*=project-item], [class*=case-study], [class*=casestudy]"

var (
	storyPath         = regexp.MustCompile(`(?i)case-stud|customer-stor|success-stor|/customers?/|/stories/|/clients?/|/portfolio/|/projects?/|/references?/`)
	storySitemapRoots = []string{"/case-studies/", "/customers/", "/case-study/", "/customer-stories/", "/success-stories/"}
	storyIndexSegment = regexp.MustCompile(`(?i)^(case-stud(y|ies)|customer-stor(y|ies)|success-stor(y|ies)|stories|customers?|clients?|portfolio|projects?|references?|our-work|work)$`)
	projectLinkPath   = regexp.MustCompile(`(?i)/(case-stud(y|ies)|customer-stor(y|ies)|success-stor(y|ies)|projects)/[^/]+/?$`)
	storyButton       = words("view project", "view case study", "read case study", "see case study", "view the case study", "read the case study", "bekijk project", "bekijk case", "voir le projet", "voir l'étude de cas", "ver proyecto", "ver caso", "zur fallstudie", "projekt ansehen")
	moreButton        = words("learn more", "read more", "view details", "see more", "find out more", "mehr erfahren", "en savoir plus", "saber más", "lees meer", "ver más")
	storyHeading      = words("case studies", "case study", "success stories", "customer stories", "client stories", "customer success stories", "casos de éxito", "casos de exito", "casos de sucesso", "études de cas", "etudes de cas", "fallstudien", "referenzen", "unsere referenzen", "referenties", "referencer", "références", "referencias", "referências", "referenze")
	mixedStoryHeading = words("testimonial", "testimonials", "partner", "partners", "reviews")
	numberedStudy     = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(case study|fallstudie|étude de cas|caso de estudio)\s*#?\s*(\d+)\s*[:\-]`)
	genericStoryTitle = regexp.MustCompile(`(?i)^(?:the |our )?(?:problems?|solutions?|challenges?|results?|approach|overview|background|outcomes?|subs?c?ribe\b.*|newsletter|address|call us|email us|contact(?: us)?|follow us|opening hours|quick links|useful links)\s*$`)
	titledStory       = regexp.MustCompile(`(?i)^(?:case study|customer story|success story|client story|customer spotlight|client spotlight|[ée]tude de cas|caso de [ée]xito|caso de estudio|fallstudie|succes ?story)\s*[:|\-–]\s*\pL.{2,}|^\pL.{2,}?\s+(?:case study|success story|customer story)\s*$`)
)

const (
	minProjectLinks    = 3
	maxStoryHeading    = 60
	maxStoryTitle      = 120
	minStorySubheading = 2
)

func (inv inventory) caseStudies() {
	pages, unknown := inv.typedPages(model.PageCaseStudies)
	result := tally{}
	for _, page := range pages {
		if !notFoundPage(page) {
			addStoryLinks(page, &result)
			if storyIndexPage(page) {
				addButtonLinks(page, moreButton, "case_studies.card_links", &result)
			}
		}
	}
	for _, page := range inv.pages {
		addButtonLinks(page, storyButton, "case_studies.story_buttons", &result)
		addProjectLinks(page, &result)
		addNumberedStudies(page, &result)
		addStoryHeadings(page, &result)
		addTitledStories(page, &result)
	}
	if proofs := inv.sitemapStories(); len(proofs) >= 2 {
		for _, evidence := range proofs {
			result.add(model.ConfidenceMedium, model.MethodLink, evidence)
		}
	}
	if !result.found() && unknown {
		inv.findings.Unknown("has_case_studies", "case_studies_page_not_fetched")
		return
	}
	result.set(inv.findings, "has_case_studies")
}

func addStoryLinks(page model.Page, result *tally) {
	stories := storyLinks(page)
	if len(stories) < 2 {
		addStoryCards(page, result)
		return
	}
	keys := make([]string, 0, len(stories))
	for key := range stories {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result.add(model.ConfidenceHigh, model.MethodLink, onPage(proof("case_studies.story_links", key, stories[key], key), page))
	}
}

func addStoryCards(page model.Page, result *tally) {
	titles := map[string]bool{}
	for _, title := range storyCardTitles(page) {
		titles[normalize(title)] = true
	}
	if len(titles) < 2 {
		return
	}
	list := make([]string, 0, len(titles))
	for title := range titles {
		list = append(list, title)
	}
	sort.Strings(list)
	result.add(model.ConfidenceMedium, model.MethodCode, proof("case_studies.story_cards", pageURL(page), strings.Join(list[:min(len(list), 5)], ", "), storyCardSelector))
}

func storyCardTitles(page model.Page) []string {
	var titles []string
	document(page).Find(storyCardSelector).Each(func(_ int, card *goquery.Selection) {
		if card.Closest(pageChrome).Length() > 0 {
			return
		}
		if title := blockText(card.Find("h2, h3, h4").First()); title != "" {
			titles = append(titles, title)
		}
	})
	return titles
}

func storyLinks(page model.Page) map[string]string {
	stories := map[string]string{}
	base, err := url.Parse(pageURL(page))
	if err != nil {
		return stories
	}
	baseKey := urlKey(pageURL(page))
	basePath := base.EscapedPath()
	document(page).Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
		if anchor.Closest(pageChrome).Length() > 0 {
			return
		}
		target, err := base.Parse(anchor.AttrOr("href", ""))
		if err != nil || registeredDomain(target.Hostname()) != registeredDomain(base.Hostname()) {
			return
		}
		if key := urlKey(target.String()); key != baseKey && storyTarget(key, baseKey, basePath, target.EscapedPath()) {
			stories[key] = blockText(anchor)
		}
	})
	return stories
}

func storyTarget(key string, baseKey string, basePath string, path string) bool {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" || storyIndexSegment.MatchString(trimmed[strings.LastIndex(trimmed, "/")+1:]) {
		return false
	}
	if strings.HasPrefix(key, baseKey+"/") {
		return storyPath.MatchString(basePath + "/")
	}
	return storyPath.MatchString(path+"/") && strings.Count(trimmed, "/") >= 1
}

func buttonTargets(page model.Page, pattern *regexp.Regexp) map[string]string {
	targets := map[string]string{}
	base, err := url.Parse(pageURL(page))
	if err != nil {
		return targets
	}
	baseKey := urlKey(pageURL(page))
	document(page).Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
		text := normalize(anchor.Text())
		if text == "" || len(strings.Fields(text)) > 6 || !pattern.MatchString(text) || anchor.Closest(pageChrome).Length() > 0 {
			return
		}
		target, err := base.Parse(anchor.AttrOr("href", ""))
		if err != nil || (target.Scheme != "http" && target.Scheme != "https") || registeredDomain(target.Hostname()) != registeredDomain(base.Hostname()) {
			return
		}
		if key := urlKey(target.String()); key != baseKey && strings.Trim(target.EscapedPath(), "/") != "" {
			targets[key] = text
		}
	})
	return targets
}

func addButtonLinks(page model.Page, pattern *regexp.Regexp, rule string, result *tally) {
	targets := buttonTargets(page, pattern)
	if len(targets) < 2 {
		return
	}
	keys := make([]string, 0, len(targets))
	for key := range targets {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result.add(model.ConfidenceMedium, model.MethodLink, onPage(proof(rule, key, targets[key], targets[key]), page))
	}
}

func addProjectLinks(page model.Page, result *tally) {
	projects := map[string]string{}
	base, err := url.Parse(pageURL(page))
	if err != nil {
		return
	}
	baseKey := urlKey(pageURL(page))
	document(page).Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
		if anchor.Closest(pageChrome).Length() > 0 {
			return
		}
		target, err := base.Parse(anchor.AttrOr("href", ""))
		if err != nil || registeredDomain(target.Hostname()) != registeredDomain(base.Hostname()) || !projectLinkPath.MatchString(target.EscapedPath()) {
			return
		}
		if key := urlKey(target.String()); key != baseKey {
			projects[key] = normalize(anchor.Text())
		}
	})
	if len(projects) < minProjectLinks {
		return
	}
	keys := make([]string, 0, len(projects))
	for key := range projects {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result.add(model.ConfidenceMedium, model.MethodLink, onPage(proof("case_studies.project_links", key, projects[key], key), page))
	}
}

func addNumberedStudies(page model.Page, result *tally) {
	text := pageText(page)
	seen := map[string]bool{}
	var labels []string
	for _, match := range numberedStudy.FindAllStringSubmatch(text, -1) {
		if number := match[2]; !seen[number] {
			seen[number] = true
			labels = append(labels, strings.TrimSpace(match[0]))
		}
	}
	if len(labels) >= 2 {
		result.add(model.ConfidenceMedium, model.MethodText, proof("case_studies.numbered_labels", pageURL(page), strings.Join(labels[:2], " | "), labels[0]))
	}
}

func addStoryHeadings(page model.Page, result *tally) {
	headings := document(page).Find("h1, h2, h3, h4").FilterFunction(func(_ int, heading *goquery.Selection) bool {
		return heading.Closest(pageChrome).Length() == 0
	})
	for index := range headings.Length() {
		heading := headings.Eq(index)
		title := blockText(heading)
		if len(title) > maxStoryHeading || !storyHeading.MatchString(title) || mixedStoryHeading.MatchString(title) {
			continue
		}
		if stories := storySubheadings(headings.Slice(index+1, headings.Length()), headingLevel(heading)); len(stories) >= minStorySubheading {
			result.add(model.ConfidenceMedium, model.MethodText, proof("case_studies.section_headings", pageURL(page), title+": "+strings.Join(stories[:min(len(stories), 5)], ", "), title))
			return
		}
	}
}

func storySubheadings(following *goquery.Selection, level int) []string {
	seen := map[string]bool{}
	var stories []string
	following.EachWithBreak(func(_ int, heading *goquery.Selection) bool {
		if headingLevel(heading) <= level {
			return false
		}
		title := blockText(heading)
		if key := normalize(title); key != "" && len(title) <= maxStoryTitle && !seen[key] && !storyHeading.MatchString(title) && !genericStoryTitle.MatchString(title) {
			seen[key] = true
			stories = append(stories, title)
		}
		return true
	})
	return stories
}

func (inv inventory) sitemapStories() []model.Proof {
	var proofs []model.Proof
	for _, link := range inv.snapshot.Links {
		if prefix, ok := storySitemapPath(linkURLPath(link)); link.Region == model.RegionSitemap && ok {
			proofs = append(proofs, linkProof(link, "case_studies.sitemap_stories", prefix))
		}
	}
	return proofs
}

func storySitemapPath(path string) (string, bool) {
	for _, prefix := range storySitemapRoots {
		if strings.HasPrefix(path, prefix) && len(path) > len(prefix) {
			return prefix, true
		}
	}
	return "", false
}

func storyIndexPage(page model.Page) bool {
	trimmed := strings.Trim(urlPath(pageURL(page)), "/")
	if trimmed == "" {
		return false
	}
	return storyPath.MatchString("/"+trimmed+"/") || storyIndexSegment.MatchString(trimmed[strings.LastIndex(trimmed, "/")+1:])
}

func addTitledStories(page model.Page, result *tally) {
	seen := map[string]bool{}
	var titles []string
	document(page).Find("h1, h2, h3, h4, a").Each(func(_ int, item *goquery.Selection) {
		if item.Closest(pageChrome).Length() > 0 {
			return
		}
		title := blockText(item)
		if key := normalize(title); key != "" && len(title) <= maxStoryTitle && !seen[key] && titledStory.MatchString(title) {
			seen[key] = true
			titles = append(titles, title)
		}
	})
	if len(titles) >= minStorySubheading {
		result.add(model.ConfidenceMedium, model.MethodText, proof("case_studies.titled_stories", pageURL(page), strings.Join(titles[:min(len(titles), 5)], " | "), titles[0]))
	}
}
