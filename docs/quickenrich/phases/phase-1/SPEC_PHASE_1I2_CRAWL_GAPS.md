# 1i2 Crawl gaps

Status: Done. Work ID `1i2-crawl-gaps`. Parity: C10.

## Goal

Fetch the pages that hold evidence 1i found only on pages we never crawled, keeping pages per site bounded.

## What the misses needed

- Every `crawl_miss` on model-ladder was matched to the page the judges quoted; nearly all of those pages were already in `crawl_links`, so discovery was fine and selection was the gap.
- Replaying the new selection on the stored links, the newly selected page is the quoted page for: `has_testimonials` 37 of 48 misses, `has_newsroom` 17 of 26, `has_reviews` 11 of 16, `has_google_reviews` 9 of 12, `has_blog` 5 of 28, `awards` 5 of 17, `has_newsletter` 5 of 25.
- About pages held 1 or 2 misses per signal and are already selected; FAQ pages (booking 7, subscriptions 5, affiliate 4) are left for later.

## Scope

| Change | Where |
| --- | --- |
| `reviews_testimonials` page type: reviews, testimonials, customer reviews, what our clients say, kind words, avis clients, Bewertungen, Kundenstimmen, recensioni, testimonianze, opiniones, testimonios, depoimentos, avaliações, recensies, ervaringen, beoordelingen, omdömen, anmeldelser, opinie | `internal/model/model.go`, `internal/links/keywords.go` |
| `news_press` page type: news, press, newsroom, press releases, in the news, news and press, latest news, media centre, Aktuelles, Neuigkeiten, Presse, actualités, noticias, novedades, prensa, nieuws, notizie, nyheter, nyheder, uutiset, aktualności | Same |
| One page each, ranked like every other type; never probed, so a site without such a link costs no extra request | `internal/links/select.go` (unchanged), `internal/crawl/probes.go` (no probe paths) |
| A fetched `news_press` page naming press releases, media coverage or "for immediate release" sets `has_newsroom` (`newsroom.news_page_text`, medium) | `internal/detect/content_newsroom.go` |

- No page is dropped: the crawl has no per-site page cap, and the two types add at most 2 fetches per site.
- Both are departures from spec 4.2, recorded in `GUIDE_SIGNALS.md` under Page selection.
- Not shipped: multilingual pricing keywords (Tarifs, Preise, Cennik, Prijzen and similar), for the 1h1 price gaps. On a re-crawl they typed 61 more pricing pages; those added no correct price and 4 or 5 wrong ones per price signal (`has_subscriptions`, lowest and highest price), because tariff lists are not plan prices. Most of the 36 missed price values sit on home or product pages we already crawl, which only the price decision can read.

## Measurement

- Two crawls of the 2,081 model-ladder sites on this Mac, one at a time, direct fetch, no proxy, `PAGELODE_AD_LIBRARY_CONCURRENCY=0`, Patchright only: `data/runs/1i2-crawl-gaps/crawl-before` (current main) and `crawl-after` (this change, with the pricing keywords later reverted).
- The local browser service failed about 36 minutes into each crawl, so the last few minutes of each had no renders (515 render errors before, 604 after).
- Signal scores compare `crawl-after` with the same crawl minus the new pages (`crawl-after-minus-new`), so site changes between crawls do not count.

| Measure | Before | After |
| --- | --- | --- |
| Pages per live site | 4.26 | 4.61 |
| Max pages on one site | 16 | 17 |
| Median and p90 seconds per site | 56.6, 90.0 | 57.3, 90.0 |
| Wall time for 2,081 sites | 40.3 min | 40.2 min |
| Share of fetch time on the new pages | 0% | 6.5% |
| Pages fetched: reviews, news | 0, 0 | 260, 419 |

| Signal | Precision before, after | Recall before, after |
| --- | --- | --- |
| `has_testimonials` | 82%, 80% | 64%, 71% |
| `has_newsroom` | 82%, 83% | 46%, 54% |
| `has_reviews` | 82%, 81% | 49%, 56% |
| `has_google_reviews` | 84%, 80% | 60%, 67% |
| `has_newsletter` | 93%, 92% | 68%, 69% |
| `has_case_studies` | 80%, 80% | 40%, 41% |
| `has_blog` | 83%, 83% | 80%, 80% |

## Invariants the tests hold

- `internal/links/links_test.go` `TestSelectReviewsAndNews`: a testimonials and a news nav link are selected; "Newsletter" and "Avis légal" are not.
- Golden cases `newsroom-news-page-press-releases` and `newsroom-news-page-blog-only`.

## Exit checklist

- [x] Misses counted per signal and page type.
- [x] Selection fetches the new pages, bounded at one page each, no probes.
- [x] Re-crawl measured: pages per site, crawl time, precision and recall.
- [x] `make check` green and pushed.
