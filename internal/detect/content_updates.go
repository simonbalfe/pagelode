package detect

import (
	"net/http"
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	updateDateLayout     = "2006-01-02"
	generatedStampWindow = 24 * time.Hour
)

var (
	earliestUpdate = time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC)
	ldUpdateKeys   = []string{"dateModified", "datePublished"}
)

type latestUpdate struct {
	at    time.Time
	proof model.Proof
}

func (l *latestUpdate) consider(at time.Time, reference time.Time, evidence model.Proof) {
	if at.Before(earliestUpdate) || !reference.IsZero() && at.After(reference.Add(generatedStampWindow)) {
		return
	}
	if at.After(l.at) {
		l.at, l.proof = at, evidence
	}
}

func detectLastUpdate(snapshot model.Snapshot, findings *Findings) {
	var latest latestUpdate
	sitemapUpdates(snapshot.Links, &latest)
	pages := fetchedPages(snapshot)
	for _, page := range pages {
		headerUpdate(page, &latest)
		structuredDataUpdates(page, &latest)
	}
	feedUpdates(snapshot, newestFetch(pages), &latest)
	if latest.at.IsZero() {
		return
	}
	findings.Set(Finding{Attribute: "last_website_update", Value: latest.at.UTC().Format(updateDateLayout), Confidence: model.ConfidenceMedium, Method: model.MethodCode, Evidence: []model.Proof{latest.proof}})
}

func datedSitemapLinks(links []model.Link, keep func(model.Link) bool) ([]model.Link, map[int64]int) {
	var dated []model.Link
	shared := map[int64]int{}
	for _, link := range links {
		if link.Region == model.RegionSitemap && link.Lastmod != nil && keep(link) {
			dated = append(dated, link)
			shared[link.Lastmod.Unix()]++
		}
	}
	return dated, shared
}

func sitemapUpdates(links []model.Link, latest *latestUpdate) {
	dated, shared := datedSitemapLinks(links, func(model.Link) bool { return true })
	for _, link := range dated {
		if generatedStamp(*link.Lastmod, link.DiscoveredAt, shared[link.Lastmod.Unix()], len(dated)) {
			continue
		}
		latest.consider(*link.Lastmod, link.DiscoveredAt, linkProof(link, "last_update.sitemap_lastmod", link.Lastmod.UTC().Format(time.RFC3339)))
	}
}

func generatedStamp(at time.Time, fetched time.Time, shared int, total int) bool {
	return fetchedNear(at, fetched) && (total < 3 || shared*2 > total)
}

func headerUpdate(page model.Page, latest *latestUpdate) {
	raw := page.ResponseHeaders["last-modified"]
	if raw == "" {
		return
	}
	at, err := http.ParseTime(raw)
	if err != nil || fetchedNear(at, page.FetchedAt) {
		return
	}
	latest.consider(at, page.FetchedAt, proof("last_update.last_modified_header", pageURL(page), "Last-Modified: "+raw, raw))
}

func structuredDataUpdates(page model.Page, latest *latestUpdate) {
	ldWalk(page, func(object map[string]any, _ bool) {
		for _, key := range ldUpdateKeys {
			raw := ldString(object[key])
			at, ok := parseDate(raw)
			if !ok || fetchedNear(at, page.FetchedAt) {
				continue
			}
			latest.consider(at, page.FetchedAt, proof("last_update.jsonld_date", pageURL(page), key+": "+raw, raw))
		}
	})
}

func feedUpdates(snapshot model.Snapshot, reference time.Time, latest *latestUpdate) {
	for _, raw := range feedDates(snapshot.RSS) {
		if at, ok := parseDate(raw); ok {
			latest.consider(at, reference, proof("last_update.feed_item", snapshot.Site.FinalURL, "feed item date: "+raw, raw))
		}
	}
}

func fetchedNear(at time.Time, fetched time.Time) bool {
	return !fetched.IsZero() && fetched.Sub(at) < generatedStampWindow
}

func newestFetch(pages []model.Page) time.Time {
	var newest time.Time
	for _, page := range pages {
		if page.FetchedAt.After(newest) {
			newest = page.FetchedAt
		}
	}
	return newest
}
