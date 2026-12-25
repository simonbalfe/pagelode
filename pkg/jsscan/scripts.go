package jsscan

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/publicsuffix"
)

const MaxScripts = 20

var libraryFile = regexp.MustCompile(`(?i)(?:^|[-._~])(?:amplify|quantserve|slideshow|jquery|modernizr|polyfills?|vendor|modules|gtm|underscore?|tween|retina|selectivizr|cufon|angular|swf|sha1|freestyle|bootstrap|d3|backbone|videojs|google[-_]analytics|material|redux|knockout|datepicker|datetimepicker|ember|react|ng|fusion|analytics|libs?|vendors?|node[-_]modules|lodash|moment|chart|highcharts|raphael|prototype|mootools|dojo|ext|yui|web[-_]?components|polymer|vue|svelte|next|nuxt|gatsby|express|koa|hapi|socket[-_.]?io|axios|superagent|request|bluebird|rxjs|ramda|immutable|flux|redux[-_]saga|mobx|relay|apollo|graphql|three|phaser|pixi|babylon|cannon|hammer|howler|gsap|velocity|mo[-_.]?js|popper|shepherd|prism|highlight|markdown[-_]?it|codemirror|ace[-_]?editor|tinymce|ckeditor|quill|simplemde|monaco[-_]?editor|pdf[-_.]?js|jspdf|fabric|paper|konva|p5|processing|matter[-_.]?js|box2d|planck|chart[-_.]?js|plotly|echarts|d3[-_.]?force|sigma|c3|nvd3|amcharts|vis[-_.]?js|dagre[-_.]?d3|cytoscape|leaflet|openlayers|ol3|mapbox|cesium|turf|moment[-_.]?timezone|luxon|dayjs|date[-_.]?fns|date[-_.]?io|flatpickr|pikaday|fullcalendar|draggable|interact|sortable|dragula|dropzone|filepond|uppy|fine[-_.]?uploader|plyr|mediaelement|flowplayer|jwplayer|video[-_.]?js|mediaelement[-_.]?js|dash[-_.]?js|hls[-_.]?js|wavesurfer|soundmanager|amplitude|pizzicato|tone|adroll|doubleclick|facebook-pixel|ga-audiences|googlesyndication|adsbygoogle|gpt|amazon-adsystem|criteo|taboola|outbrain|bidswitch|spotxchange|yahoo|media\.net|contextweb|openx|pubmatic|rubiconproject|indexexchange|appnexus|liveintent|triplelift|verizonmedia|synacor|sonobi|yieldmo|gumgum|smartadserver|mopub|pubnative|inmobi|chartboost|tapjoy|admob|unityads|vungle|flurry|matomy|altitude|dataxu|thetradedesk|exponential|zypmedia|quantcast|mediamath|mgid|revcontent|powerlinks|rhythmone|airpush|smaato|adcolony|leadbolt|mobfox|nativo|revjet|smartyads|avocarrot|epom|imobile|supersonicads|loopme|applovin|pandora|mytarget|bidvertiser|chitika|popads|propellerads|buysellads|adhit|hilltopads|plugrush|popcash|popunder|revenuehits|trafficjunky|trafficfactory|smartoasis|framework|webpack|runtime)(?:[-._~][\w]*)*\.js$`)

var cdnHosts = []string{"cloudfront.net", "akamaihd.net", "azureedge.net", "fastly.net", "b-cdn.net", "cdn.shopify.com"}

func LibraryScript(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return libraryFile.MatchString(path.Base(parsed.Path))
}

func Allowed(script, page *url.URL) bool {
	if script == nil || page == nil || script.Scheme != "http" && script.Scheme != "https" {
		return false
	}
	host := strings.ToLower(script.Hostname())
	if host == "" {
		return false
	}
	if site(host) == site(strings.ToLower(page.Hostname())) {
		return true
	}
	for _, cdn := range cdnHosts {
		if host == cdn || strings.HasSuffix(host, "."+cdn) {
			return true
		}
	}
	return false
}

func site(host string) string {
	host = strings.TrimPrefix(host, "www.")
	if domain, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return domain
	}
	return host
}

func ScriptURLs(rawHTML string, base *url.URL) []string {
	if base == nil || base.Hostname() == "" {
		return nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rawHTML))
	if err != nil {
		return nil
	}
	var urls []string
	seen := make(map[string]struct{})
	doc.Find("script[src]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		src := strings.TrimSpace(s.AttrOr("src", ""))
		if src == "" {
			return true
		}
		ref, err := url.Parse(src)
		if err != nil {
			return true
		}
		resolved := base.ResolveReference(ref)
		resolved.Fragment = ""
		out := resolved.String()
		if !Allowed(resolved, base) || LibraryScript(out) {
			return true
		}
		if _, ok := seen[out]; ok {
			return true
		}
		seen[out] = struct{}{}
		urls = append(urls, out)
		return len(urls) < MaxScripts
	})
	return urls
}

func Inline(rawHTML string) string {
	dom, err := goquery.NewDocumentFromReader(strings.NewReader(rawHTML))
	if err != nil {
		return ""
	}
	var combined strings.Builder
	dom.Find("script:not([src])").Each(func(_ int, selection *goquery.Selection) {
		combined.WriteString(selection.Text())
		combined.WriteByte('\n')
	})
	return combined.String()
}
