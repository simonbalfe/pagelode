package detect

import (
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	minNameChars  = 2
	maxNameChars  = 60
	maxNameWords  = 6
	maxFileTokens = 5
	minOwnLabel   = 3
)

var (
	logoAffixes = regexp.MustCompile(`(?i)^(?:(?:the )?logo(?:tipo)? (?:of|for|de|del|du|von|di|da)\s+|logo[:\s-]+)|[\s:|-]*(?:logo|logotype|logomark|wordmark|image|icon|brand)$`)
	junkName    = regexp.MustCompile(`(?i)^(?:logo|logos|image|img|picture|photo|client|clients|customer|customers|brand|icon|placeholder|avatar|company|partner|testimonial|slide|banner|thumbnail|graphic|svg|default|group|frame|vector|layer|rectangle|ellipse|path|asset|artboard|union|subtract|copy|hero|cover|background|bg|header|footer|menu|arrow|close|search|play|cart|clientes?|kunden|klanten|clienti|untitled.*|(?:image|logo|client|customer|brand|group|frame|slide|photo)[\s_-]*\d+|\d+)$`)
	fileSplit   = regexp.MustCompile(`[-_ .+%@~]+`)
	stampPrefix = regexp.MustCompile(`^\d{6,}`)
	domainLike  = regexp.MustCompile(`(?i)://|^www\.|^\S+\.[a-z]{2,}(/\S*)?$|^\S*_\S*$`)
	personAlt   = regexp.MustCompile(`(?i)^(?:photo|picture|portrait|image|foto)\s+(?:de\s+|of\s+|du\s+|von\s+|di\s+)?(?:profil|profile|perfil)\b|\b(?:profile|avatar)\s+(?:photo|picture|image|pic)\b|^portrait\s+(?:of|de)\b|^\pL[\pL'-]+\s+\pL\.$`)
	fileNoise   = map[string]bool{
		"logo": true, "logos": true, "logotype": true, "svg": true, "png": true, "jpg": true, "jpeg": true, "webp": true, "avif": true,
		"color": true, "colour": true, "white": true, "black": true, "dark": true, "light": true, "grey": true, "gray": true, "mono": true,
		"monochrome": true, "full": true, "wordmark": true, "primary": true, "client": true, "clients": true, "customer": true, "customers": true,
		"brand": true, "trusted": true, "small": true, "large": true, "icon": true, "image": true, "img": true, "copy": true,
		"horizontal": true, "vertical": true, "new": true, "final": true, "rgb": true, "cmyk": true, "transparent": true, "bw": true,
		"mv2": true, "desktop": true, "mobile": true, "tint": true, "reversed": true, "negative": true, "positive": true,
		"removebg": true, "preview": true, "scaled": true, "cropped": true,
	}
	sizeToken   = regexp.MustCompile(`^(?:\d{6,}|\d+x\d*|\d+(?:px)?|v\d+|[0-9a-f]{6,}|[a-z0-9]{20,})$`)
	socialHosts = map[string]bool{
		"linkedin.com": true, "twitter.com": true, "x.com": true, "facebook.com": true, "instagram.com": true, "youtube.com": true,
		"g2.com": true, "capterra.com": true, "trustpilot.com": true, "google.com": true, "apple.com": true, "github.com": true,
		"wikipedia.org": true, "crunchbase.com": true,
	}
	titleHow    = regexp.MustCompile(`(?i)^how\s+(.{2,60}?)\s+(?:uses?|used|using|scales?|scaled|grows?|grew|increased?|doubled|tripled|saved?|cuts?|cut|reduced?|improved?|boosted?|achieved?|builds?|built|transformed?|drives?|drove|turned|got|went|automated?|streamlined?|saw|reached?|generated?|launched?|switched|moved|gets|made|keeps?|kept|runs?|ran|leveraged?|leverages?|won|wins|rebuilt|replaced|migrated|accelerated?|simplified?)\b`)
	titleSuffix = regexp.MustCompile(`(?i)^(.{2,60}?)\s+(?:case study|success story|customer story)\b`)
	titlePrefix = regexp.MustCompile(`(?i)^(?:case study|customer story|success story)\s*[:|-]\s*(.{2,60}?)(?:\s*[:|-]|$)`)
	titleLabel  = regexp.MustCompile(`(?i)^(?:(?:customer|client|success) stor(?:y|ies)|case stud(?:y|ies))\s+`)
	titleStops  = map[string]bool{"read": true, "view": true, "see": true, "watch": true, "download": true, "explore": true, "discover": true, "learn": true, "more": true, "all": true, "full": true, "we": true, "our": true, "you": true, "your": true, "to": true, "i": true, "my": true, "this": true, "they": true, "the": true, "a": true, "an": true, "it": true}
)

func cleanLogoText(raw string) (string, bool) {
	name := strings.TrimSpace(spaces.ReplaceAllString(raw, " "))
	for range 2 {
		name = strings.TrimSpace(logoAffixes.ReplaceAllString(name, ""))
	}
	if len(name) < minNameChars || len(name) > maxNameChars || len(strings.Fields(name)) > maxNameWords || junkName.MatchString(name) || domainLike.MatchString(name) || personAlt.MatchString(name) || alphanumeric(name) == "" {
		return "", false
	}
	if strings.IndexFunc(name, unicode.IsLetter) < 0 || strings.HasPrefix(name, "[") {
		return "", false
	}
	return name, true
}

func nameFromFile(src string) (string, string, bool) {
	if src == "" {
		return "", "", false
	}
	file := src
	if parsed, err := url.Parse(src); err == nil {
		file = path.Base(parsed.Path)
	}
	if decoded, err := url.PathUnescape(file); err == nil {
		file = decoded
	}
	var words []string
	for _, token := range fileSplit.Split(strings.TrimSuffix(file, path.Ext(file)), -1) {
		token = stampPrefix.ReplaceAllString(token, "")
		lowered := strings.ToLower(token)
		if token == "" || fileNoise[lowered] || sizeToken.MatchString(lowered) {
			continue
		}
		words = append(words, capitalise(token))
	}
	if len(words) == 0 || len(words) > maxFileTokens {
		return "", "", false
	}
	name, ok := cleanLogoText(strings.Join(words, " "))
	return name, file, ok
}

func nameFromLink(base string, href string, own string) (string, string, bool) {
	if href == "" || strings.HasPrefix(href, "#") {
		return "", "", false
	}
	host := hostOf(resolveURL(base, href))
	domain := registeredDomain(host)
	if host == "" || domain == own || socialHosts[domain] {
		return "", "", false
	}
	name, ok := cleanLogoText(capitalise(companyLabel(domain)))
	return name, host, ok
}

func capitalise(word string) string {
	if word == "" || strings.ContainsFunc(word, unicode.IsUpper) {
		return word
	}
	runes := []rune(word)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func alphanumeric(text string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func OwnName(snapshot model.Snapshot, name string) bool {
	return ownName(name, companyDomain(snapshot))
}

func ownName(name string, own string) bool {
	label := alphanumeric(companyLabel(own))
	return len(label) >= minOwnLabel && strings.Contains(alphanumeric(name), label)
}

func caseStudyCandidates(page model.Page) []customerCandidate {
	if notFoundPage(page) {
		return nil
	}
	titles := append(storyCardTitles(page), slices.Sorted(maps.Values(storyLinks(page)))...)
	var candidates []customerCandidate
	for _, title := range titles {
		if name, ok := customerInTitle(title); ok {
			candidates = append(candidates, customerCandidate{name: name, rule: "customer_names.case_study_title", matched: title, label: "case study", url: pageURL(page)})
		}
	}
	return candidates
}

func customerInTitle(title string) (string, bool) {
	title = strings.TrimSpace(spaces.ReplaceAllString(title, " "))
	for _, pattern := range []*regexp.Regexp{titleHow, titleSuffix, titlePrefix} {
		match := pattern.FindStringSubmatch(title)
		if match == nil && pattern == titleHow {
			match = pattern.FindStringSubmatch(titleLabel.ReplaceAllString(title, ""))
		}
		if match == nil {
			continue
		}
		name := strings.TrimSpace(match[1])
		first, _, _ := strings.Cut(strings.ToLower(name), " ")
		if titleStops[first] || len(strings.Fields(name)) > 5 || !startsUpper(name) {
			continue
		}
		return name, true
	}
	return "", false
}

func startsUpper(text string) bool {
	for _, r := range text {
		return unicode.IsUpper(r) || unicode.IsDigit(r)
	}
	return false
}
