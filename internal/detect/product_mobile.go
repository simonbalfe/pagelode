package detect

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	iosApp      = regexp.MustCompile(`(?i)\b(apps|itunes)\.apple\.com/([a-z]{2}/)?app/[^?#]*?/?id(\d+)`)
	androidApp  = regexp.MustCompile(`(?i)\bplay\.google\.com/store/apps/details\?(?:[^#]*&)?id=([a-z0-9_.]+)`)
	appLinks    = regexp.MustCompile(`(?i)\.app\.link\b|\.onelink\.me\b`)
	appAnchors  = words("download on the app store", "get it on google play", "download the app", "available on the app store", "get it on the app store")
	itunesMeta  = regexp.MustCompile(`(?i)app-id=(\d+)`)
	androidMeta = regexp.MustCompile(`(?i)app-id=([a-z0-9_.]+)`)
	publicApps  = regexp.MustCompile(`(?i)/nhs-app/|com\.nhs\.online|\bnhs\s+app\b`)
	ownApp      = regexp.MustCompile(`(?i)\b(?:(?:download|get|check out|try|use)\s+(?:our|the)\s+(?:[\p{L}'’]+\s+){0,2}app|(?:our|my)\s+(?:[\p{L}'’]+\s+){0,2}(?:mobile\s+)?app|(?:notre|l['’])\s*application\s+mobile|notre\s+appli(?:cation)?|unsere\s+app|nuestra\s+app|aplikacja\s+mobilna|aplicaci[oó]n\s+m[oó]vil|aplicativo|app\s+m[oó]vel|nossa\s+app|la\s+nostra\s+app|onze\s+app|mobiln[ií]\s+aplikace|(?:download|get|install)\s+(?:the\s+|our\s+)?(?:[\p{L}'’]+\s+){0,2}mobile\s+app(?:lication)?|(?:scarica|descarga|baixe|t[ée]l[ée]charge[rz]?|lade|herunterladen|download)\s+(?:l['’]\s*|la\s+|a\s+|die\s+|de\s+)?(?:nuova\s+|nueva\s+|neue\s+)?app\b|appen\s+v[aå]r|uygulamay[ıi]\s+indir|\bapp\s+(?:per|para|pour|f[üu]r|for)\s+(?:android|ios|iphone|smartphone))\b`)
	appService  = regexp.MustCompile(`(?i)^\s+(?:development|developers?|design|agency|studio|builders?|store|stores|ideas?|projects?)\b`)
	storeWords  = regexp.MustCompile(`(?i)\b(?:app\s*store|google\s*play|play\s*store|ios|android|iphone|qr\s+codes?)\b`)

	nonAlphanumeric = regexp.MustCompile(`[^a-z0-9]+`)
)

const storeWordDistance = 200

func (inv inventory) mobileApp() {
	var result tally
	platform := hostingPlatform(inv.snapshot.Site)
	for _, link := range inv.snapshot.Links {
		if source, ok := inv.byURL[urlKey(link.SourceURL)]; ok && articlePage(source) || platform.outside(link.SourceURL) {
			continue
		}
		appLink(link, inv.domain, platform, &result)
	}
	for _, page := range inv.pages {
		if platform.outside(pageURL(page)) {
			continue
		}
		appPage(page, platform, &result)
		appText(page, &result)
	}
	result.set(inv.findings, "has_mobile_app")
}

type appPlatform struct {
	label  string
	own    string
	tenant string
}

func hostingPlatform(site model.Site) appPlatform {
	website := strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(site.Website), "https://"), "http://")
	website, _, _ = strings.Cut(strings.TrimPrefix(website, "www."), "/")
	final, err := url.Parse(site.FinalURL)
	if err != nil || website == "" || hostOf(site.FinalURL) == website {
		return appPlatform{}
	}
	label := companyLabel(registeredDomain(hostOf(site.FinalURL)))
	own, _, _ := strings.Cut(website, ".")
	own = nonAlphanumeric.ReplaceAllString(own, "")
	if len(label) < 4 || len(own) < 4 || own == label || !strings.Contains(nonAlphanumeric.ReplaceAllString(strings.ToLower(final.Path), ""), own) {
		return appPlatform{}
	}
	return appPlatform{label: label, own: own, tenant: hostOf(site.FinalURL) + strings.TrimSuffix(strings.ToLower(final.Path), "/")}
}

func (p appPlatform) outside(raw string) bool {
	parsed, err := url.Parse(raw)
	if p.tenant == "" || err != nil {
		return false
	}
	return !strings.HasPrefix(hostOf(raw)+strings.ToLower(parsed.Path), p.tenant)
}

func (p appPlatform) names(app string) bool {
	app = strings.ToLower(app)
	return p.label != "" && strings.Contains(app, p.label) && !strings.Contains(app, p.own)
}

func appLink(link model.Link, domain string, platform appPlatform, result *tally) {
	target := linkURL(link)
	if publicApps.MatchString(target) || platform.names(target) {
		return
	}
	if match := iosApp.FindString(target); match != "" {
		result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "mobile.app_store_link", match))
		return
	}
	if match := androidApp.FindString(target); match != "" {
		result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "mobile.play_store_link", match))
		return
	}
	if appLinks.MatchString(target) && (ownLink(link, domain) || chromeRegion(link)) {
		result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "mobile.app_link", appLinks.FindString(target)))
		return
	}
	if appAnchors.MatchString(linkAnchor(link)) {
		result.add(model.ConfidenceMedium, model.MethodLink, linkProof(link, "mobile.app_anchor", appAnchors.FindString(linkAnchor(link))))
	}
}

func appPage(page model.Page, platform appPlatform, result *tally) {
	doc := document(page)
	target := pageURL(page)
	doc.Find(`meta[name="apple-itunes-app"]`).Each(func(_ int, meta *goquery.Selection) {
		if content := meta.AttrOr("content", ""); itunesMeta.MatchString(content) && !platform.names(content) {
			result.add(model.ConfidenceHigh, model.MethodCode, proof("mobile.smart_banner_meta", target, "apple-itunes-app "+content, itunesMeta.FindString(content)))
		}
	})
	doc.Find(`meta[name="google-play-app"]`).Each(func(_ int, meta *goquery.Selection) {
		if content := meta.AttrOr("content", ""); androidMeta.MatchString(content) && !platform.names(content) {
			result.add(model.ConfidenceHigh, model.MethodCode, proof("mobile.google_play_meta", target, "google-play-app "+content, androidMeta.FindString(content)))
		}
	})
	doc.Find("img[alt]").Each(func(_ int, image *goquery.Selection) {
		if alt := normalize(image.AttrOr("alt", "")); appAnchors.MatchString(alt) || alt == "app store" || alt == "google play" {
			result.add(model.ConfidenceMedium, model.MethodCode, proof("mobile.badge_alt", target, "badge alt: "+alt, alt))
		}
	})
}

func appText(page model.Page, result *tally) {
	text := pageText(page)
	for _, location := range ownApp.FindAllStringIndex(text, -1) {
		if appService.MatchString(text[location[1]:]) || publicApps.MatchString(text[location[0]:location[1]]) {
			continue
		}
		window := text[max(location[0]-storeWordDistance, 0):min(location[1]+storeWordDistance, len(text))]
		if store := storeWords.FindString(window); store != "" {
			result.add(model.ConfidenceMedium, model.MethodText, proof("mobile.app_text", pageURL(page), snippet(text, location[0], location[1]), text[location[0]:location[1]]+" + "+store))
			return
		}
	}
}
