package detect

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	youtubeChannel = regexp.MustCompile(`(?i)\byoutube\.com/(@|channel/|c/|user/)`)
	youtubeAny     = regexp.MustCompile(`(?i)\byoutube\.com/`)
	youtubeVideo   = regexp.MustCompile(`(?i)\byoutube\.com/(watch|embed|shorts|playlist)|\byoutu\.be/`)
)

func (inv inventory) youtube() {
	result := tally{}
	for _, link := range inv.snapshot.Links {
		if channel := youtubeChannel.FindString(linkURL(link)); channel != "" {
			result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "youtube.channel_link", channel))
		}
	}
	for _, page := range inv.pages {
		youtubeSameAs(page, &result)
		youtubeLabelledLinks(page, &result)
	}
	result.set(inv.findings, "has_youtube_channel")
}

func youtubeSameAs(page model.Page, result *tally) {
	for _, object := range jsonLD(page) {
		for _, same := range ldStrings(object["sameAs"]) {
			if youtubeChannel.MatchString(same) {
				result.add(model.ConfidenceHigh, model.MethodCode, proof("youtube.jsonld_sameas", pageURL(page), "sameAs "+same, same))
			}
		}
	}
}

func youtubeLabelledLinks(page model.Page, result *tally) {
	document(page).Find(`a[href*="youtube.com"]`).Each(func(_ int, anchor *goquery.Selection) {
		href := anchor.AttrOr("href", "")
		if youtubeVideo.MatchString(href) || !youtubeAny.MatchString(href) {
			return
		}
		label := strings.ToLower(anchor.AttrOr("aria-label", "") + " " + anchor.AttrOr("title", "") + " " + anchor.Find("img").AttrOr("alt", ""))
		if strings.Contains(label, "youtube") {
			result.add(model.ConfidenceMedium, model.MethodLink, onPage(proof("youtube.labelled_link", href, label, "youtube"), page))
		}
	})
}
