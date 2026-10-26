---
type: Research
title: Comparison with Jina Reader, Firecrawl, and Context.dev
description: Reliability, speed, and content coverage of PageLode against Jina Reader, Firecrawl, and Context.dev over a 100-URL set, and the fixes it prompted.
tags: [benchmark, comparison, extraction]
generated: { by: human:simon, at: 2026-10-26T04:26:53Z }
---
# Comparison with Jina Reader and Firecrawl

Measured on 24 October 2026 from one Mac on a home connection. One run per tool; treat the numbers as a snapshot, not a benchmark suite.

## Method

- 100 URLs: 30 from the Hacker News front page, 25 Wikipedia articles, and 45 chosen to cover documentation, blogs, news sites, JavaScript-heavy marketing pages, and bot-protected sites (Cloudflare, DataDome, Akamai, PerimeterX).
- PageLode: `pagelode --json` and the `pagelode serve` API, headed Chrome, no proxy, no persisted routes.
- Jina: `r.jina.ai` with no API key (free tier).
- Firecrawl: `POST /v2/scrape` with `formats: ["markdown"]` on the free plan (10 requests a minute).
- "Returned content" means non-empty Markdown. A bot-challenge page counted as content is called out separately.
- Word overlap compares the set of words of five or more letters after stripping links. It is an approximation.

## Reliability

| 100 URLs | PageLode (before fixes) | PageLode (after fixes) | Jina (free) | Firecrawl (free) |
|---|---|---|---|---|
| Returned content | 95 | 96 | 93 | 97 |
| Bot-challenge page returned as content | 0 | 0 | 3 | 1 |

- Jina returned the challenge page for Product Hunt, Glassdoor, and Crunchbase. PageLode returned real content for all three.
- Jina answered 403 for apnews.com, nytimes.com, medium.com, stackoverflow.com, arxiv.org, and etsy.com.
- Firecrawl refused nytimes.com, reddit.com, and linkedin.com with a policy 403. PageLode returned content for all three; the reddit result was 451 characters.
- PageLode failed on bloomberg.com, zillow.com, and amazon.com, which Firecrawl returned (the Amazon result was 436 characters). Airbnb was flaky for PageLode.

## Speed and throughput

| Setup | Wall time for 100 URLs | Returned content | 429 responses |
|---|---|---|---|
| PageLode API, 20 concurrent | 8.8 s (11.4 URLs/s) | 97 | 0 |
| PageLode API, 100 concurrent | 11.0 s (9.1 URLs/s) | 96 | 0 |
| Jina, 3 concurrent | 227 s (0.44 URLs/s) | 93 | a few |
| Jina, 10 concurrent | 211 s (0.47 URLs/s) | 84 | 214 |
| Jina, 100 concurrent | 108 s (0.93 URLs/s) | 47 | 521 |
| Firecrawl, sequential, paced to its limit | 650 s | 97 | 0 |

- Jina's free tier throttles, so more concurrency only produced more 429s and more failed URLs.
- Firecrawl's free plan allows about 10 requests a minute, and rejected requests still count against it. The wall time is set by that limit, not by Firecrawl's processing speed.
- Firecrawl's median of 0.42 s is not comparable: 84 of 100 responses were served from its cache. A cache hit on cnn.com took 1.1 s, and the same page with `maxAge: 0` took 4.8 s.
- Median time per request in a sequential run of the original build: PageLode 0.48 s, Jina 5.3 s.

## Content found by the comparison

The original build returned far less text than Firecrawl on about 19 of 94 pages. Four causes, all fixed in `885cf05` and `84cba05`:

1. **Single-block extraction.** Readability returned only its best block, so homepages, repository pages, Q&A pages, and listings lost most of their text. `--mode auto` now converts the whole cleaned page when the article covers under half of it.
2. **Consent dialogs picked as the article.** Etsy and block.xyz returned their cookie or privacy text. Dialogs are now removed first.
3. **`aria-hidden` wrappers.** Pudding.cool wrapped its whole story in one. Regions of 200 or more characters are now kept.
4. **Mangled footnote links.** The Markdown converter was given a full URL where it expected a domain, producing `http://https:%2F%2F…` links. Links now resolve against the page URL.

Characters returned, original build against the fixed build:

| Page | Before | After |
|---|---|---|
| apnews.com | 9k | 118k |
| stackoverflow.com question | 8k | 162k |
| imdb.com title | 7k | 38k |
| booking.com | 1.9k | 19k |
| docs.stripe.com/payments | 0.6k | 6.6k |
| pudding.cool | 0.4k | 3.8k |
| etsy.com (`--scroll 12`, headed) | 2.8k | 25.5k |

The 12,000 character limit was a separate cause of truncation on long pages; `--max-chars 0` removes it.

After the fixes, 12 pages still return far less text than Firecrawl:

- GitHub repository pages: the file table is loaded by JavaScript.
- cnn.com: 39.8k against 96.7k characters.
- Twitter, Notion, and a few marketing pages.

## Bot protection

- DataDome passed Etsy from headed Chrome without a proxy on one run. Headless Chrome was blocked (403 with a DataDome captcha) on every later attempt, as `browser-service.md` predicts.
- A consent dialog that sets `body { position: fixed }` freezes scrolling. `scroll` now clears `overflow`, `height`, and `position` on `html` and `body` before scrolling.
- The Etsy result depends on this machine's IP and may not hold elsewhere.

## Caveats

- One run per tool, one network, one day.
- Jina and Firecrawl were measured on free tiers with no key and a free key. Paid tiers have higher limits.
- The word-overlap figures are approximate and count text the other tool may reasonably omit.
- The 100-URL set is not a random sample of the web.
