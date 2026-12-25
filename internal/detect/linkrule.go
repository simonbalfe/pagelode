package detect

import (
	"regexp"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

type linkRule struct {
	name       string
	subdomains []string
	paths      []string
	urls       *regexp.Regexp
	anchors    *regexp.Regexp
	denyAnchor *regexp.Regexp
	menuOnly   bool
}

type linkHit struct {
	kind    string
	matched string
}

func (r linkRule) hrefHit(link model.Link, domain string) (linkHit, bool) {
	if contactLink(link) {
		return linkHit{}, false
	}
	own := ownLink(link, domain)
	if own && len(r.subdomains) > 0 {
		if label := subdomainLabel(linkHost(link), domain); slices.Contains(r.subdomains, label) {
			return linkHit{kind: "subdomain", matched: label + "."}, true
		}
	}
	if own && len(r.paths) > 0 {
		if prefix, ok := r.ownPath(link); ok {
			return linkHit{kind: "path", matched: prefix}, true
		}
	}
	if r.urls != nil {
		target := strings.ToLower(linkURL(link))
		if location := r.urls.FindStringIndex(target); location != nil {
			return linkHit{kind: "url", matched: target[location[0]:location[1]]}, true
		}
	}
	return linkHit{}, false
}

func (r linkRule) match(link model.Link, domain string) (model.Confidence, linkHit, bool) {
	if hit, ok := r.hrefHit(link, domain); ok {
		return model.ConfidenceHigh, hit, true
	}
	if r.menuOnly && !menuLink(link) {
		return "", linkHit{}, false
	}
	if r.anchors != nil && !strings.HasPrefix(strings.ToLower(link.HrefRaw), "mailto:") {
		if anchor := linkAnchor(link); anchor != "" && len(strings.Fields(anchor)) <= 6 && (r.denyAnchor == nil || !r.denyAnchor.MatchString(anchor)) {
			if location := r.anchors.FindStringSubmatchIndex(anchor); location != nil {
				return model.ConfidenceMedium, linkHit{kind: "anchor", matched: matchedText(anchor, r.anchors, location)}, true
			}
		}
	}
	return "", linkHit{}, false
}

func (r linkRule) proof(link model.Link, hit linkHit) model.Proof {
	return linkProof(link, r.name+"."+hit.kind, hit.matched)
}

func (r linkRule) ownPath(link model.Link) (string, bool) {
	path := linkURLPath(link)
	prefix, ok := pathPrefix(path, r.paths...)
	if !ok {
		return "", false
	}
	return prefix, !r.menuOnly || menuLink(link) && strings.Count(path, "/") <= 2
}
