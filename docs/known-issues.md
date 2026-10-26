---
type: Plan
title: Known extraction issues
description: Open extraction problems found in the 26 October 2026 Common Crawl run and replay, with the evidence for each and the next step to take.
tags: [issues, extraction, browser, classification, planning]
sources:
  - resource: ../pkg/fetch/orchestrator.go
    title: Extraction waterfall
  - resource: ../pkg/fetch/signatures.json
    title: Shared block signatures
  - resource: ../browser-service/src/render/challenge.ts
    title: Browser challenge settling
  - resource: ../data/e2e-cc10k-20261026T214101Z/e2e.duckdb
    title: 10,000-URL run (local, not committed)
  - resource: ../data/e2e-replay-20261026T221937Z/e2e.duckdb
    title: Replay of the 1,069 bad URLs after the fixes (local, not committed)
generated: { by: human:simon, at: 2026-10-26T22:30:00Z }
---
# Known extraction issues

These are the problems left after the fixes of 26 October 2026 (rejected certificates stop at HTTP, Anubis and LiteSpeed bot checks, soft 404 and parked-domain titles, separate Lightpanda slots, the 200-character / 10% rule for replacing held HTTP content, failed results naming the last engine, PDF text, the anti-bot vendor on every attempt, Imperva's tracking script no longer counting as a block, and CapSolver running only for DataDome and Cloudflare challenges).

## How the numbers were measured

- `data/cc-10k.txt` (10,000 Common Crawl URLs, 9,360 hosts) through the full `/extract` waterfall: Apple M4 Pro, no proxy, headless Google Chrome, 150 pages at once, 40 Chrome slots, `CAPSOLVER_API_KEY` unset. Result: 8,983 `ok`, 811 `failed`, 206 `dead` in 9m22s. The machine was behind Cloudflare WARP, so every request left from a Cloudflare address, not a home IP; anti-bot blocks in this run are higher than they would be from a residential IP.
- After the fixes, only the 1,069 bad URLs (failed, dead, or junk `ok`) were replayed. A clean full rerun has not been done, so speed claims are untested.
- Both runs store every engine's raw HTML, attempts, and events in DuckDB under `data/` (gitignored). The harness that produced them is not in the repository.
- Browser timings include waiting for one of the 40 Chrome slots, so they overstate engine time.

## Open issues

| # | Issue | Evidence | Next step |
|---:|---|---|---|
| 1 | Cloudflare challenges are not passed | 81 pages had a Cloudflare challenge header at HTTP; Chrome got content for 6. 70 ended as "challenge remained after browser settling". Through Evomi residential and mobile proxies HTTP still got 74 Cloudflare challenges, and CapSolver `AntiCloudflareTask` solved 0 of 10 | Measure headed Chrome (the run used headless) through a residential proxy; Cloudflare stays Chrome-first, CapSolver last |
| 2 | 403, 429, and 503 block pages | 177 pages blocked at HTTP with an HTML error status; Chrome rescued 41 (23%). Through a mobile proxy, 88 of these had no anti-bot vendor at all (maintenance pages, IP or country rules, Wordfence, hosting firewalls) and 17 were plain Cloudflare 403s | Group by `antiBot` in the next run; the vendor-less ones are not solvable and should fail fast |
| 3 | DataDome solved inside Chrome needs a supported user agent | CapSolver's DataDome task accepts Chrome up to 155; the installed Chrome is 156, so the browser-side DataDome solve fails with "unsupported userAgent". No live DataDome challenge appeared at HTTP through a proxy CapSolver accepts, so the HTTP-side `DatadomeSliderTask` path is covered by tests only | Re-test against a DataDome challenge served over HTTP; track CapSolver's supported versions against the Chrome in the browser image |
| 4 | Challenge settling overruns the render deadline | Settling tries up to 3 × 15 s; the hard render deadline is `timeout_ms` + 15 s. In the replay, 25 Cloudflare pages that used to end as "challenge remained" at about 53 s hit "render exceeded 60000 ms" instead. Same failure, about 60 s of Chrome each | Cap settling to the time left in the render, and stop early when a challenge does not change between attempts |
| 5 | Every remaining challenge is reported as Cloudflare | `remainingChallenge` in `challenge.ts` returns `vendor: "cloudflare"` for any page still challenged, including Anubis and LiteSpeed | Return the vendor that matched, so failure stats and the Go `Solver` see the real vendor |
| 6 | Slow and unreachable hosts still go to Chrome | HTTP timeouts: 136 pages, 11 rescued by Chrome, 3.1 page-hours. Chrome page loads that hit 45 s: 79. DNS failures: 65, 11 rescued, likely because the Go resolver was overloaded at 150 pages at once rather than because the hosts were down | Retry DNS failures once over HTTP before Chrome; shorten the Chrome page-load timeout when HTTP already timed out |
| 7 | Empty extraction after rendering | 113 failures in the replay are "no readable content after extraction", many after both Lightpanda and Chrome rendered | Sample the stored HTML: framesets, image-only pages, iframes, and content that `ExtractHTML` cleaning removes |
| 8 | Lightpanda often hands off to Chrome | In the original run Lightpanda settled 695 of 1,511 pages (46%); 715 pages went on to Chrome after Lightpanda reported `needs_render` or `thin`, so they rendered twice | Find which pages Lightpanda cannot render (by marker or framework) and send those straight to Chrome |
| 9 | Client-app pages still render every time | 591 pages had usable HTTP content but were held and rendered; 289 of the browser's wins added under 200 characters or 10%. The new rule keeps HTTP content, but the render still runs | Find a signal that predicts when rendering adds content, so the render can be skipped |
| 10 | Chrome-won pages are small | Median 1,118 characters for Chrome against 5,682 for HTTP; 84 of 765 under 200 characters | Check for consent walls, partial renders, and error pages Chrome still accepts |
| 11 | Scanned PDFs and plain PDF text | 30 PDFs have no text layer and fail. PDF text is plain, with no headings or tables, and its quality is unchecked | Decide on OCR; compare PDF text with a reference extractor on the 67 that now work |
| 12 | Other non-HTML responses | 23 `unknown` content types (archives, signatures, downloads) fail | Decide which types to support; fail them without retries |
| 13 | 5xx is not retried over HTTP | 42 pages failed with HTTP 500 or 502 | Retry once over HTTP before escalating to Chrome |
| 14 | Dead-page titles are title-only and partly English | Soft 404 and parked-domain detection reads only the title, in 7 languages | Collect more titles from new runs; consider body text for parked pages |
| 15 | No clean full rerun after the fixes | Speed and Chrome-load gains are inferred from the analysis and the replay | Re-run the 10,000 URLs with at least 3 GB of free disk (the first rerun ran out of space) and compare |
| 16 | `/healthz` lists three engines | It reports `tls`, `patchright`, `capsolver` and omits `lightpanda` and `replay` | List every configured engine |
| 17 | The CLI skips the extraction limiter | `pagelode extract` calls the pipeline directly, so parallel CLI runs are not capped | Decide whether the CLI should share `PAGELODE_MAX_CONCURRENCY` |
| 18 | The end-to-end harness lives outside the repository | The run and replay used a throwaway Go program and DuckDB build script | Add a supported way to run a URL list through `/extract` and save attempts, raw HTML, and failure reasons |

## Failure reasons after the fixes

From the replay of the 1,069 bad URLs:

| Reason | Pages |
|---|---:|
| HTTP 404 | 191 |
| Timeout | 131 |
| Blocked: 403, 429, or 503 with HTML | 127 |
| No readable content after extraction | 113 |
| Rejected TLS certificate | 79 |
| DNS not resolved | 52 |
| HTTP 500 | 35 |
| Cloudflare challenge remained | 34 |
| Chrome render exceeded 60 s | 33 |
| Unsupported content type | 23 |
| Soft 404 or parked-domain title | 22 |
| `ERR_ADDRESS_UNREACHABLE` | 16 |
| HTTP 410 | 13 |
| Imperva challenge | 12 |
