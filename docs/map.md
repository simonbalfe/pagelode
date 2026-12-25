---
type: Reference
title: Site mapping
description: How pagelode map and POST /map discover a site's page URLs, sample and deduplicate crawls, report templates and endpoints, and pick typed pages such as about, pricing, and contact.
tags: [map, crawling, sitemap, cli, api]
sources:
  - resource: ../pkg/sitemap/
    title: Site mapping package
  - resource: ../internal/cli/
    title: CLI package
  - resource: ../internal/api/
    title: API server package
  - resource: ../scripts/discovery-bench.sh
    title: Discovery benchmark script
generated: { by: human:simon, at: 2026-10-20T22:08:52Z }
---
# Site mapping

`pagelode map` and `POST /map` list the page URLs of one site. Flags are listed in the [CLI reference](cli.md#pagelode-map). To see the data endpoints a single page calls, use `pagelode map endpoints`; see [endpoint discovery](discovery.md).

```sh
pagelode map example.com
pagelode map --depth 3 --limit 2000 example.com
pagelode map --include '/blog/*' --exclude '/blog/tag/*' example.com
pagelode map --render auto --explore https://app.example.com
pagelode map --json example.com
pagelode map --types example.com
```

## How it finds URLs

It reads `robots.txt` sitemaps (including `.xml.gz`), follows sitemap indexes (up to 25 sitemaps), falls back to `/sitemap.xml` and `/sitemap_index.xml`, then crawls page links breadth-first from the start page. URLs are canonicalized (fragments and tracking parameters removed), deduplicated, and limited to the site's host and its `www` twin.

The crawl is built to find the right pages, not every page:

- **Depth.** `--depth 1` reads only the start page; the default `2` also reads the pages it links to. At most 200 pages are fetched.
- **Sampling.** Every discovered URL is listed, but only the first 20 pages of one URL shape (host, first path segment, segment count, query names) are fetched for further links, so 5,000 tag pages cost 20 fetches.
- **Duplicates.** A page whose visible text is a near-duplicate (simhash within 3 bits, at least 200 characters) of one already read adds its links to the list but is not expanded.
- **Robots.** Pages that the `User-agent: *` rules of `robots.txt` disallow are listed when linked but never fetched; `robotsSkipped` counts them.
- **Scripts.** `<script src>` files from the same site, its subdomains, or an app CDN such as CloudFront (up to 20), and inline scripts, are scanned for endpoints with the shared scanner described in [endpoint discovery](discovery.md#script-endpoints), reported as `endpoints`. Common library and framework runtime files (`jquery.min.js`, `react-dom.*.js`, Next.js `framework-*.js`) are skipped, static assets are ignored, and template or concatenated parts become `{param}`, so ``fetch(`/api/users/${id}`)`` is listed as `/api/users/{param}`. Relative paths resolve against the page that loaded the script. `endpointMethods` gives the HTTP methods seen at call sites such as `fetch(url, {method: "POST"})` or `axios.post(url)`, for endpoints where one is known.
- **Templates.** `--json` groups the URLs into path templates such as `/tag/*` with a count and sample URLs, so one sample per page type can be scraped.
- **Browser.** `--render auto` loads a page in the browser service only when the HTTP result needs JavaScript (up to 25 pages); `always` renders every crawled page up to that cap. `--explore` also scrolls and clicks safe controls on the start page (up to 5 pages) and lists the URLs it reaches; it needs `--render auto` or `always`. Without a browser service these options fall back to HTTP with a warning.

## JSON report

`--json` returns the URLs with the source that found each one, the page templates, and the endpoint paths found in scripts:

```json
{
  "url": "https://example.com/",
  "outcome": "ok",
  "urls": [
    { "url": "https://example.com/pricing", "source": "sitemap" },
    { "url": "https://example.com/blog/hello", "source": "link" }
  ],
  "summary": { "urlsFound": 214, "sitemapsRead": 2, "pagesCrawled": 61, "pagesRendered": 3, "robotsSkipped": 4, "durationMs": 5210, "limited": false },
  "endpoints": ["https://example.com/api/products", "https://example.com/api/cart/{param}"],
  "endpointMethods": { "https://example.com/api/cart/{param}": ["POST"] },
  "templates": [{ "pattern": "/blog/*", "count": 120, "samples": ["https://example.com/blog/hello"] }]
}
```

Scrape one sample of each template rather than every URL. The command exits `1` only when no URL was found and nothing could be loaded.

## Page types

`--types` (`"types": true` on the API) picks the best page of each business page type from the start page's links, so a caller can fetch the about, pricing, or contact page without guessing paths. Without `--json` it prints one `type<TAB>url` line per page instead of the URL list; with `--json` the report gains a `pages` array:

```json
"pages": [
  { "type": "about", "url": "https://www.example.com/about", "anchor": "About us", "region": "nav", "score": 11, "source": "link" },
  { "type": "products_services", "url": "https://www.example.com/products", "anchor": "Products", "region": "header", "score": 11, "source": "link" },
  { "type": "products_services", "url": "https://www.example.com/products/crm", "anchor": "CRM", "region": "header", "score": 7, "source": "link" },
  { "type": "contact", "url": "https://www.example.com/contact-us", "score": 6, "source": "sitemap" }
]
```

The types, in output order, are `about`, `team`, `products_services`, `contact`, `offices_locations`, `pricing`, `case_studies`, `partners`, `integrations`, `industries`, `trust_security_legal`, `careers`, `blog`, and `docs_help`. A type with no match is left out; `pages` is `[]` when nothing matched.

- **Links.** Every `<a href>` and `<area href>` on the start page is read with its anchor text (falling back to `aria-label`, `title`, or image `alt`), its region (`header`, `nav`, `footer`, or `body`), and the menu list it sits in. Only links on the site's registered domain are classified, so `careers.example.com` counts.
- **Matching.** A link matches a type when a keyword such as `pricing`, `about us`, or `case studies` covers whole tokens of its first two path segments, or appears as a word in an anchor of at most six words. Under content sections such as `/blog/` or `/webinars/` the second segment must be the keyword alone, so `/blog/our-team-grows` is not a team page. A few rules drop false matches: a body link whose only keyword is `company` is not an about page, `Team plan` in a product menu is not a team page, login or support links are not case studies, and `technology partners` is an integration page rather than a partner page.
- **Scoring.** A URL keyword and an anchor keyword add 3 each, a header or nav link adds 2 and a footer link 1, a one-segment path adds 2 and a two-segment path 1, and a link on the start page's exact host adds 1. `trust_security_legal` prefers security, trust, and compliance pages over a DPA, and a DPA over a legal page. Ties go to the shorter URL; for contact, a non-sales link wins.
- **Caps.** One page per type, except up to 3 `offices_locations` pages and up to 5 `products_services` pages: the products index plus pages in the same menu or under its path. When the index heads a header or nav dropdown, the dropdown's other untyped items fill the remaining slots, skipping login, signup, demo, and content links.
- **Sitemap fallback.** When no start-page link matches a type, sitemap URLs from the report are classified by path alone (`source: "sitemap"`, no anchor or region). `industries` falls back to `/solutions/<name>` pages.
- **Dead pages.** Pages the crawl fetched that returned 404 or 410 or have a soft-404 title are never selected; the next candidate wins.

The start page is always read for `--types`, even when the sitemap already filled `--limit`. Sitemap fallback only sees URLs within `--limit`, `--include`, and `--exclude`.

## API

```sh
curl -sS http://localhost:8083/map \
  -H 'content-type: application/json' \
  -d '{"url":"https://example.com","depth":3,"render":"auto"}'
```

`POST /map` takes `{"url", "limit", "maxDurationMs", "subdomains", "include", "exclude", "depth", "render", "explore", "types", "blockAssets"}` and returns the same report; `"types": true` adds `pages`.

## Benchmark

`scripts/discovery-bench.sh <site>` compares a map against Katana, when installed, and prints URL counts per source. See [what PageLode can take from Katana](katana.md).
