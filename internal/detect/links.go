package detect

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var localePrefix = regexp.MustCompile(`^/[a-z]{2}(-[a-z]{2})?(/|$)`)

func linkURL(link model.Link) string {
	if link.URLNormalized != "" {
		return link.URLNormalized
	}
	return link.HrefRaw
}

func linkHost(link model.Link) string {
	return hostOf(linkURL(link))
}

func linkAnchor(link model.Link) string {
	return normalize(link.AnchorText)
}

func linkProof(link model.Link, rule string, matched string) model.Proof {
	evidence := proof(rule, linkURL(link), strings.TrimSpace(link.AnchorText), matched)
	if link.SourceURL != evidence.URL {
		evidence.SourceURL = link.SourceURL
	}
	evidence.SourcePageType = link.SourcePageType
	evidence.Region = link.Region
	return evidence
}

func onPage(evidence model.Proof, page model.Page) model.Proof {
	evidence.SourceURL = pageURL(page)
	evidence.SourcePageType = page.PageType
	return evidence
}

func ownLink(link model.Link, domain string) bool {
	return link.IsInternal || (domain != "" && registeredDomain(linkHost(link)) == domain)
}

func headerRegion(link model.Link) bool {
	return link.Region == model.RegionHeader || link.Region == model.RegionNav
}

func chromeRegion(link model.Link) bool {
	return headerRegion(link) || link.Region == model.RegionFooter
}

func linkURLPath(link model.Link) string {
	parsed, err := url.Parse(linkURL(link))
	if err != nil {
		return ""
	}
	path := strings.ToLower(strings.TrimSuffix(parsed.EscapedPath(), "/"))
	if trimmed := localePrefix.ReplaceAllString(path, "/"); localePrefix.MatchString(path) && trimmed != "/" {
		path = strings.TrimSuffix(trimmed, "/")
	}
	return path
}

func pathUnder(path string, prefixes ...string) bool {
	_, ok := pathPrefix(path, prefixes...)
	return ok
}

func pathPrefix(path string, prefixes ...string) (string, bool) {
	for _, prefix := range prefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") || strings.HasPrefix(path, prefix+".") {
			return prefix, true
		}
	}
	return "", false
}

func linkPath(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(parsed.EscapedPath()), "/")
}

func pathSegments(raw string) []string {
	var segments []string
	for _, segment := range strings.Split(linkPath(raw), "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	return segments
}

func urlKey(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(raw)
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.") + strings.TrimSuffix(strings.ToLower(parsed.EscapedPath()), "/")
}

func resolveURL(base string, href string) string {
	parsed, err := url.Parse(base)
	if err != nil {
		return href
	}
	resolved, err := parsed.Parse(href)
	if err != nil {
		return href
	}
	return resolved.String()
}

func contactLink(link model.Link) bool {
	lower := strings.ToLower(link.HrefRaw)
	return strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:")
}
