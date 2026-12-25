package crawl

import (
	"context"
	"net"
	"regexp"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	adLibraryMeta    = "meta"
	adLibraryMaxAds  = 5
	adLibraryTimeout = 90 * time.Second
)

var metaPixel = regexp.MustCompile(`\bconnect\.facebook\.net/[^"'\s]*/fbevents\.js|\bfbq\(\s*['"]init['"]|\bfacebook\.com/tr/?\?id=`)

func (r *run) lookupAdLibrary(ctx context.Context) <-chan *model.AdLibrary {
	result := make(chan *model.AdLibrary, 1)
	domain := links.RegisteredDomain(r.site.FinalDomain)
	if domain == "" {
		domain = links.RegisteredDomain(r.host)
	}
	if r.crawler.adLibrary == nil || domain == "" || net.ParseIP(domain) != nil || !r.homeHasMetaPixel() {
		result <- nil
		return result
	}
	go func() {
		lookup, cancel := context.WithTimeout(ctx, adLibraryTimeout)
		defer cancel()
		result <- metaAdLibrary(lookup, r.crawler.adLibrary, domain)
	}()
	return result
}

func (r *run) homeHasMetaPixel() bool {
	for _, page := range r.pages {
		if page.PageType == model.PageHome && (metaPixel.MatchString(page.HTML) || metaPixel.MatchString(page.RawHTML)) {
			return true
		}
	}
	return false
}

func metaAdLibrary(ctx context.Context, library *fetch.AdLibrary, domain string) *model.AdLibrary {
	check := &model.AdLibrary{Library: adLibraryMeta, Query: domain, URL: fetch.AdLibrarySearchURL(domain), CheckedAt: time.Now().UTC()}
	ads, err := library.ActiveAds(ctx, domain)
	if err != nil {
		check.Error = err.Error()
		return check
	}
	check.Results = len(ads)
	for _, ad := range ads {
		link := ad.LinkTo(domain)
		if link == "" {
			continue
		}
		check.Ads = append(check.Ads, model.LibraryAd{ID: ad.ID, PageName: ad.PageName, StartDate: ad.StartDate, LinkURL: link, URL: fetch.AdLibraryURL(ad.ID)})
		if len(check.Ads) == adLibraryMaxAds {
			break
		}
	}
	return check
}

func (r *run) awaitAdLibrary(result <-chan *model.AdLibrary) {
	if check := <-result; check != nil {
		r.site.AdLibraries = append(r.site.AdLibraries, *check)
	}
}
