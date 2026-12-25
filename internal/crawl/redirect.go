package crawl

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

var linkInBioDomains = []string{"linktr.ee", "linkin.bio", "lnk.bio", "beacons.ai", "bio.link", "taplink.cc", "campsite.bio", "linkpop.com", "solo.to", "hoo.be"}

type nameSource struct {
	name  string
	value string
}

func redirectType(inputHost, finalURL string) model.RedirectType {
	parsed, err := url.Parse(finalURL)
	if err != nil {
		return model.RedirectNone
	}
	finalHost := strings.ToLower(parsed.Hostname())
	if links.RegisteredDomain(finalHost) != links.RegisteredDomain(inputHost) {
		return model.RedirectOtherDomain
	}
	path := strings.Trim(parsed.Path, "/")
	if strings.TrimPrefix(finalHost, "www.") != strings.TrimPrefix(inputHost, "www.") || path != "" {
		return model.RedirectSameDomainPath
	}
	if finalHost == inputHost && parsed.Scheme == "https" {
		return model.RedirectNone
	}
	return model.RedirectSameSite
}

func relatedRedirect(inputHost, finalURL string, page parsed) (bool, string) {
	inputDomain := links.RegisteredDomain(inputHost)
	key := alphanumeric(firstLabel(inputDomain))
	if len(key) < 3 {
		return true, "input domain name " + inputDomain + " too short to compare"
	}
	final, err := url.Parse(finalURL)
	if err != nil {
		return true, "final URL unparseable"
	}
	finalHost := strings.ToLower(final.Hostname())
	finalKey := alphanumeric(firstLabel(links.RegisteredDomain(finalHost)))
	if len(finalKey) >= 4 && strings.Contains(key, finalKey) {
		return true, "final domain " + finalHost + " is part of " + inputDomain
	}
	for _, source := range nameSources(finalHost, final.Path, page) {
		if strings.Contains(alphanumeric(source.value), key) {
			return true, source.name + " \"" + source.value + "\" contains " + key
		}
	}
	if linkBack := linkTo(page, inputDomain); linkBack != "" {
		return true, "final page links back to " + linkBack
	}
	return false, "no mention of " + key + " in final host, path, title, og:site_name, application-name, h1, or links"
}

func nameSources(finalHost, finalPath string, page parsed) []nameSource {
	siteName, _ := page.doc.Find(`meta[property="og:site_name"]`).First().Attr("content")
	appName, _ := page.doc.Find(`meta[name="application-name"]`).First().Attr("content")
	return []nameSource{
		{"final host", finalHost},
		{"final path", finalPath},
		{"title", page.title},
		{"og:site_name", siteName},
		{"application-name", appName},
		{"h1", page.h1},
	}
}

func linkTo(page parsed, domain string) string {
	found := ""
	page.doc.Find("a[href],link[href]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		href, _ := selection.Attr("href")
		target, err := url.Parse(strings.TrimSpace(href))
		if err != nil || target.Hostname() == "" {
			return true
		}
		if links.RegisteredDomain(strings.ToLower(target.Hostname())) == domain {
			found = href
			return false
		}
		return true
	})
	return found
}

func firstLabel(domain string) string {
	label, _, _ := strings.Cut(domain, ".")
	return label
}

func alphanumeric(value string) string {
	value = strings.ReplaceAll(strings.ToLower(value), "&", "and")
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func linkInBioHost(finalURL string) bool {
	parsed, err := url.Parse(finalURL)
	if err != nil {
		return false
	}
	domain := links.RegisteredDomain(strings.ToLower(parsed.Hostname()))
	for _, candidate := range linkInBioDomains {
		if domain == candidate {
			return true
		}
	}
	return false
}
