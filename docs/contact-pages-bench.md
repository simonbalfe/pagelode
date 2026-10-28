# Contact pages bench (Kai Karlstrom, 27 October 2026)

Bench by Kai Karlstrom against commit `c292529`, plus follow-up notes and a local reproduction. Use case: find a named person's phone number and email on an institution's own pages (US K-12 districts, colleges, local government). Kai uses Jina Reader for this today.

## Verdict

Not yet a Jina replacement for contact extraction. Most losses happen after a successful fetch: the extractor deletes the block holding the number, or the classifier accepts static HTML that JavaScript fills in later.

| Gold records (311 findable, 1,081 URLs) | Hits | % | Excluding 54 refused URLs (281) |
|---|---|---|---|
| Jina | 308 | 99.0% | 278 (98.9%) |
| Plain Python fetch | 187 | 60.1% | 187 (66.5%) |
| PageLode `auto` | 133 | 42.8% | 133 (47.3%) |
| PageLode `full` | 175 | 56.3% | 175 (62.3%) |

- As a fallback behind a plain fetch, PageLode reached 79.1% of gold records; Jina in that role reached 99.7%.
- 66 gold records found by PageLode and not the plain fetch; 1 found by PageLode and not Jina.
- PDF gold records (13): Jina 10, plain 8, PageLode 0 in both modes.
- Drift: 45 records no reader finds today (excluded); 14 records sat on excluded URLs.

## Method

- **Readers**, run sequentially in one worker per URL: Jina (`r.jina.ai`), plain Python fetch to text (PDFs to text), `POST /extract` with `mode: auto`, and with `mode: full`. Request body `{"url", "mode", "maxChars": 0, "scroll": 0}`, 120 s client timeout. Fetch only; no model, no search.
- **Build**: cross-compiled for darwin/arm64 in `golang:1.26.0-bookworm` with `andybalholm/brotli` raised from v1.2.0 to v1.2.7.
- **Browser service**: native macOS, Node 22.23.4, installed Google Chrome, `BROWSER_SERVICE_HEADLESS=true`, `BROWSER_SERVICE_CONCURRENCY=8`.
- **Server**: `PAGELODE_MAX_CONCURRENCY=16`, no proxy, no `CAPSOLVER_API_KEY`; defaults otherwise (settle 2,000 ms, timeout 90 s, route TTL 30 min, protected `crunchbase.com`).
- **Network**: residential, outside the US (UTC+1), unreliable DNS.
- **Corpus**: 1,169 public contact, staff-directory and department pages. 88 URLs dropped for local DNS/connect errors, leaving 1,081.
- **Gold set**: 370 verified (page, person, number) records on 362 URLs; 13 PDFs; 25 with an extension. A hit needs the 10-digit number, the last name as a whole word, and the extension if any.
- **Union recall**: per URL, the union of US numbers (or emails) found by any reader; fax and main lines count.
- **Usable page**: content returned, not an error, empty body, or bot wall.

## Results on 1,081 URLs

| Reader | Usable | Phones / union | Emails / union | Median chars |
|---|---|---|---|---|
| Jina | 92.9% | 10,452 / 11,750 (89.0%) | 11,308 / 11,474 (98.6%) | 17,712 |
| Plain fetch | 60.5% | 9,212 (78.4%) | 2,343 (20.4%) | 3,116 |
| PageLode `auto` | 68.3% | 6,096 (51.9%) | 4,692 (40.9%) | 1,885 |
| PageLode `full` | 61.8% | 6,098 (51.9%) | 5,126 (44.7%) | 1,664 |

| Served by (`auto`) | Outcome | URLs | p50 ms | p95 ms |
|---|---|---|---|---|
| tls | ok | 648 | 625 | 2,040 |
| patchright | ok | 128 | 3,829 | 17,224 |
| capsolver (label only) | failed | 225 | 2,601 | 53,825 |
| tls | failed (non-HTML) | 73 | 1,264 | 6,138 |
| tls | dead | 4 | 953 | 1,229 |
| patchright | dead | 3 | 3,725 | 6,359 |

| Reader | p50 ms | p95 ms |
|---|---|---|
| PageLode | 938 | 45,779 |
| Plain fetch | 908 | 5,316 |
| Jina | 4,099 | 16,126 |

| Platform | URLs | `auto` served TLS / Chrome / failed | Phone union | Plain | Jina | `auto` | `full` |
|---|---|---|---|---|---|---|---|
| Unknown | 392 | 183 / 33 / 176 | 2,525 | 78% | 97% | 50% | 54% |
| Finalsite | 198 | 185 / 11 / 2 | 904 | 97% | 98% | 44% | 55% |
| Apptegy | 188 | 142 / 43 / 3 | 732 | 5% | 100% | 46% | 52% |
| CivicPlus | 142 | 54 / 16 / 72 | 5,929 | 98% | 82% | 55% | 56% |
| Granicus / GovDelivery | 70 | 17 / 20 / 33 | 926 | 1% | 100% | 37% | 0% |
| WordPress | 43 | 26 / 2 / 15 | 255 | 66% | 95% | 73% | 76% |
| Edlio | 27 | 27 / 0 / 0 | 409 | 68% | 73% | 75% | 80% |
| Blackboard / SchoolMessenger | 13 | 10 / 3 / 0 | 52 | 92% | 100% | 31% | 17% |
| Catapult / SchoolPointe | 8 | 4 / 0 / 4 | 18 | 39% | 100% | 17% | 17% |

On all 1,169 URLs: Jina 322/325 gold (99.1%), plain 187 (57.5%), `auto` 134 (41.2%), `full` 176 (54.2%); PageLode outcomes 789 ok, 372 failed, 8 dead.

## What worked

- **TLS step**: served 648 of 1,081 URLs, 73% under one second; usable on 738 URLs against the plain fetch's 654.
- **Sites that refuse plain clients**: on 70 Granicus/GovDelivery city pages the plain fetch got 403 on 68; `auto` returned 346 of 926 union numbers, plain 6.
- **Link targets kept**: 2,369 of 4,692 PageLode emails exist only in `mailto:` targets.
- **Telemetry**: every failure category below came from attempt fields alone.
- **Learned routes**: 62 URLs on 26 hosts went straight to Chrome; 53 succeeded.
- **Edlio**: the one platform where PageLode beat both plain fetch and Jina.

## Where records were lost

Records Jina hit and PageLode missed: 175 in `auto`, 134 in `full`.

| Cause | `auto` | `full` |
|---|---|---|
| TLS-served; number in static HTML; extractor dropped it | 94 | 51 |
| Chrome-served; number in static HTML; extractor dropped it | 5 | 14 |
| TLS "usable HTML"; number only in Jina's rendered read | 21 | 18 |
| Chrome-served; number not in static HTML | 6 | 1 |
| Every local client refused (HTTP/2 `PROTOCOL_ERROR`) | 30 | 30 |
| Non-HTML response (PDF) | 9 | 8 |
| Cloudflare challenge | 4 | 4 |
| HTTP 403 / 503 | 3 | 3 |
| Empty after render | 1 | 4 |
| TLS-served; plain fetch failed; cause unknown | 2 | 1 |

### 1. The cleaner removes contact blocks

- `cleanedBody` (`pkg/fetch/extract.go`) removes `nav,footer,header,aside,form,…`; `auto` keeps only the readability article when it covers at least half the cleaned body.
- Of the 51 `full` losses, 43 sit in the last fifth of the page text (median 93% down): footers. 26 are department lines, 7 main, 6 direct, 3 extensions, 9 unlabelled.
- Finalsite: 185 of 198 pages served by TLS, yet PageLode kept 44% (`auto`) / 55% (`full`) of the phone union against 97% for plain text of the same HTML. Dropped numbers sat in `div.fsLocationPhone`, `a.fb_tellink`, `div.f-contact`, and `aside`.
- `removeOverlays` also drops dialogs; some districts put "Contact us" in a modal.

### 2. Removing `form` empties ASP.NET pages

- 14 pages where `auto` found 3+ numbers and `full` at most a fifth: `auto` 391, `full` 0, Jina 436. Median `full` output 269 characters.
- 10 of the 14 are Granicus/GovDelivery city sites; WebForms wraps the whole body in one `<form>`.

### 3. Cloudflare email protection not decoded on the TLS path

- 33 TLS pages carried 2,440 `/cdn-cgi/l/email-protection#<hex>` links; 1,892 decode to an address; 3 appeared in PageLode's text. PageLode 114 emails vs Jina 1,757 on those pages. `[email protected]` appeared 188 times.
- Scheme: first byte is the key; each following byte XOR the key is one character.

### 4. PDFs return nothing

- 73 URLs ended `failed` with TLS `ok` / "non-HTML response" (56 `.pdf`, 17 extensionless downloads). Plain and Jina each read 61 of them (451 and 425 numbers).
- 8 responses exceeded the 12 MB cap (6 PDFs) and went to Chrome, which returned nothing.

### 5. JavaScript-filled pages accepted as "usable HTML"

- All 21 `auto` records lost this way were on Apptegy district sites. Median TLS Apptegy page was 4,284 characters, above the 500-character thin rule.
- The render score only rises when total visible text is short, and Apptegy's header, nav and footer keep it long.
- Chrome renders were also incomplete: on Apptegy pages sent to Chrome, Markdown held 39% (`auto`) / 57% (`full`) of Jina's numbers. Renders use `domcontentloaded` + 2,000 ms settle, never send `wait_for`, `quiet()` can return early, and `page.content()` ignores iframes.

### 6. Cloudflare blocks PageLode but not plain Python

- 84 URLs failed with "cloudflare challenge remained"; on 79 the TLS step got 403 first. Plain Python got HTTP 200 on 68 of them (12 hosts, 2,526 numbers). 69 of 72 CivicPlus failures are this case; plain got 200 on 135 of 142 CivicPlus pages.
- Over the whole set, TLS got 403 on 120 URLs; plain got 200 on 67 of them.
- **Hypothesis (untested)**: fresh sessions sent a Chrome 150 TLS/HTTP2 fingerprint and user agent but none of `sec-ch-ua*`, `sec-fetch-*`, `priority`, a non-Chrome `accept`, `cache-control`/`pragma: no-cache`, and `en-GB`. A real Chrome always sends those on navigation, so the mismatch reads as automation. Python claims nothing, so nothing mismatches. Headless Chrome on a non-US residential IP was then challenged too. The replay header set already matched Chrome but only ran with a proxy-backed clearance.

| Wall | URLs | Hosts | Plain status | Plain usable | Jina usable |
|---|---|---|---|---|---|
| Cloudflare challenge remained | 84 | 20 | 200 ×68, 403 ×11, 404 ×4, 429 ×1 | 68 | 49 |
| Akamai reference block | 30 | 7 | 403 ×30 | 0 | 29 |
| HTTP 403 with HTML | 26 | 10 | 403 ×25, 503 ×1 | 0 | 26 |
| PerimeterX | 7 | 4 | 403 ×7 | 0 | 5 |
| reCAPTCHA remained | 5 | 1 | 999 ×5 | 0 | 4 |
| Imperva | 3 | 3 | 200 ×3 | 2 | 2 |
| Empty after render | 14 | 13 | 200 ×12, 403 ×2 | 10 | 8 |

Akamai and plain-403 walls block both local clients while Jina reads them, which points to IP reputation or geography.

### 7. Locally refused hosts

54 URLs on 38 hosts failed in every local client (Go `PROTOCOL_ERROR`, Chrome `ERR_HTTP2_PROTOCOL_ERROR`, Python "Remote end closed connection"). Jina read all 54 (118 numbers, 30 gold records). Run from outside the US, PageLode needs a US exit (`PAGELODE_PROXY_URL`), which also enables clearance replay.

### 8. Failure telemetry and cost

- 295 of 372 failures report `provider: "capsolver"` with no CapSolver attempt (no key configured); the label comes from `tryCapSolver`.
- Failures: p50 2.6 s, p95 53.8 s, 4,441 s total on 1,081 URLs, against 1,305 s for all 776 successes.

### 9. Smaller items

- `maxChars` defaults to 12,000 on `/extract` and CLI `extract`, 0 on `/batch` and CLI `batch`. Truncating at 12,000 would remove 3,467 of 6,096 numbers and 2,517 of 4,692 emails, but only 3 of 133 gold hits.
- JSON-LD renders only Organization, Product and FAQPage; `Person`, `ContactPoint`, `GovernmentOrganization`, `EducationalOrganization`/`School`, `telephone` and `email` are dropped.
- `sameSiteLinks` keeps only exact-host links, at most 100.
- Learned routes and clearances are memory-only unless Postgres is configured.
- The `full` read ran seconds after `auto` and inherited its learned routes (128 `full` reads went straight to Chrome against 53 in `auto`).
- No per-request engine choice; forcing Chrome needed `PAGELODE_PROTECTED_DOMAINS=com,org,net,edu,gov,us,…`.

## Setup and security notes

- `browser-service/Dockerfile` downloads amd64-only Google Chrome, so the image cannot build on arm64; the shipped headed Xvfb image was never run in the bench.
- The headless default is for development; the stealth work targets the headed image.
- `browser-service/package.json` requires `>=22.19.0`; the Dockerfile base is `node:22.21.1-bookworm-slim`. Node2Shell (CVE-2026-111497, Brotli decoder, disclosed 2026-10-21) is fixed in 22.23.4, 24.22.1 and 26.12.1.
- `go.mod` pins `github.com/andybalholm/brotli v1.2.0` (indirect via tls-client); v1.2.7 adds "Detect and report invalid stream earlier". Whether the Go port shared the C bug is not established.
- The 12 MB TLS and 32 MB browser response caps are sensible.

## How Kai uses Jina

Only the plain `https://r.jina.ai/<url>` call: no API key, no headers (`X-Engine`, `X-Wait-For-Selector`, `X-Target-Selector`, `X-Remove-Selector`, `X-With-Links-Summary`, `X-Proxy`). Its defaults explain the gap:

| Jina default | Bench evidence |
|---|---|
| Fetches from Jina's servers, apparently US-based | Read all 54 locally refused URLs |
| Renders JavaScript | 100% phone recall on Apptegy and Granicus |
| Keeps the whole page | Median 17,712 chars; 98% on Finalsite footers |
| Reads PDF text | 10 of 13 PDF gold records |
| Reads many walls | 29 of 30 Akamai, 26 of 26 plain-403 pages |
| Decodes Cloudflare emails as a side effect of rendering | 1,757 vs 114 emails on 33 pages |

## Caveats

- Headless Chrome on macOS, not the headed Docker image; no proxy; no CapSolver; non-US residential exit.
- No raw HTML stored; element-level causes rest on aggregate evidence and a small manual check.
- The plain baseline keeps visible text only, so its email recall is low.
- Not tested: `pagelode map` for staff-page discovery, a browser-always pass, the headed image, a US proxy, CapSolver.

## Local reproduction (27 October 2026)

21 public URLs (Finalsite, Apptegy, CivicPlus, Granicus, Blackboard, three Thrillshare PDF rosters), same four readers, `--max-chars 0`, commit `ce7ffa7`, headless Chrome, no proxy, UK residential network.

| Reader | Phones / 123 union | Emails / 221 union |
|---|---|---|
| Plain fetch | 107 (87%) | 93 (42%) |
| Jina | 117 (95%) | 220 (100%) |
| PageLode `auto` | 39 (32%) | 53 (24%) |
| PageLode `full` | 41 (33%) | 54 (24%) |

- All three PDFs: `failed`, "non-HTML response".
- `my.edenpr.org`: plain 47 numbers, Chrome-rendered PageLode 0.
- Apptegy `ycsd.org/staff`: the staff list is in the server-rendered Nuxt HTML, so not every Apptegy page needs a render.
- A pure-Go PDF reader (`github.com/ledongthuc/pdf`) merged table columns and scrambled kerned text on these rosters; `pdftotext -layout` read them cleanly.

## Fixes applied (27 October 2026)

| Loss | Change |
|---|---|
| Cleaner drops contact blocks (94 / 51 records) | `auto` and `full` append every `tel:`, `mailto:`, phone and email found anywhere on the page but missing from the Markdown under `## Contacts outside the main content`, labelled by enclosing block or nearest heading. `article` is unchanged. |
| `form` removal empties ASP.NET pages | A form is dropped only when it holds under half the body's text. |
| Cloudflare email protection | `/cdn-cgi/l/email-protection#` links and `data-cfemail` elements are decoded before conversion. |
| PDFs return nothing (9 / 8 records, 73 failures) | PDF bodies are kept (cap 64 MB, 12 MB for everything else) and converted with `pdftotext -layout`; no text layer returns `scanned_pdf`. The Docker image installs `poppler-utils`. |
| Fresh-session header mismatch (Cloudflare hypothesis) | Fresh sessions send Chrome 150's navigation headers: `sec-ch-ua` (`"Not;A=Brand";v="8", "Chromium";v="150", "Google Chrome";v="150"`), `sec-ch-ua-mobile`, `sec-ch-ua-platform: "macOS"`, `sec-fetch-*`, `priority`, Chrome's `accept`, and `en-US`. Not yet measured against a CivicPlus set that 403s. |
| No caller control over JavaScript-filled pages | `engine: auto \| http \| browser` on `/extract` and `--engine` on the CLI. |

Rerun of the 21-URL reproduction with `--max-chars 0`:

| Reader | Phones / 123 union | Emails / 222 union |
|---|---|---|
| Jina | 117 (95%) | 220 (99%) |
| PageLode before, `auto` | 39 (32%) | 53 (24%) |
| PageLode before, `full` | 41 (33%) | 54 (24%) |
| PageLode after, `auto` | 117 (95%) | 127 (57%) |
| PageLode after, `full` | 118 (96%) | 129 (58%) |

- All three PDFs now return text with every number the plain fetch found.
- `my.edenpr.org`: 0 to 54 numbers.
- Remaining email gap was mostly `lmsd.org` (Finalsite `insertEmail` scripts); fixed in the second round below.

## Second round: Jina parity (27 October 2026)

| Change | Why |
|---|---|
| Decode Finalsite `insertEmail(id, reversedDomain, reversedUser)` scripts | Finalsite staff directories write every address with JavaScript (91 on one `lmsd.org` page) |
| HTML-unescape Cloudflare-decoded emails | Edlio entity-encodes addresses before Cloudflare protects them, so the XOR result was `&#84;&#67;…` |
| `Contact:` lines from JSON-LD `telephone`/`email`, including nested `contactPoint`, `employee`, `member`, `department`, `subOrganization` | Structured contact data was dropped |
| Plain HTTP/1.1 retry (`provider: "plain"`) after a TLS 403, 429, or 503, before the browser | Kai's 68 URLs where plain Python got 200 and PageLode got 403 |
| Failure `provider` is the last provider tried, not `capsolver` | 295 failures were mislabelled |
| `waitFor` / `--wait-for` CSS selector passed to the browser's `wait_for` | Directories that fill in after the quiet wait |
| Rendered HTML appends up to 10 same-site iframe bodies | `page.content()` dropped embedded directories |
| `github.com/andybalholm/brotli` v1.2.0 to v1.2.7 | Node2Shell follow-up |

53-URL corpus (Finalsite, Apptegy, CivicPlus, Edlio/Blackboard, Granicus, community colleges, five PDF rosters), `--max-chars 0`, headless Chrome, no proxy, UK residential network. `base` is commit `ce7ffa7`.

| Reader | Phones / 924 union | Emails / 510 union | p50 latency |
|---|---|---|---|
| Plain Python fetch | 907 (98%) | 236 (46%) | |
| Jina | 909 (98%) | 470 (92%) | about 4 s (Kai's bench) |
| PageLode `ce7ffa7`, `auto` | 177 (19%) | 173 (34%) | 1.3 s |
| PageLode `ce7ffa7`, `full` | 183 (20%) | 180 (35%) | 0.8 s |
| PageLode now, `auto` | 916 (99%) | 503 (99%) | 0.6 s |
| PageLode now, `full` | 911 (99%) | 505 (99%) | 0.7 s |

- On 20 CivicPlus directory pages from this network, both the old and new builds got HTTP 200 over TLS; the 403s in Kai's bench did not reproduce, so the plain retry and fresh-session headers are covered by unit tests only.
- On 9 Apptegy pages, forcing the browser found 2 numbers the TLS read missed; no platform signature was added.
- The Node part of the security note no longer applies: `browser-service/Dockerfile` now builds on `oven/bun:1.3.5-debian`.

Still open: `maxChars` default mismatch between `/extract` and `/batch`, a failure time budget, `sameSiteLinks` registrable-domain matching, persistent routes without Postgres, and the arm64 browser image.
