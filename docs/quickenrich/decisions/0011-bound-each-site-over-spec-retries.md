# Bound each site's time instead of following the spec's retries

Status: Accepted

Date: 2026-10-30.

## Context

* **Slow sites held slots**: the spec's retries (5 s, 30 s, honour Retry-After, 2 retries on optional fetches) and uncapped sitemaps let one slow site hold a crawl slot for minutes. At 30M sites, a slot held for minutes is the cost.

## Decision

* **Optional fetches get one attempt**: robots.txt, llms.txt, feeds, sitemap files and probes.
* **Retry waits are capped** at `PAGELODE_RETRY_WAIT_MAX` (5 s), and a breaker gives later requests one attempt once a page has exhausted its retries.
* **Sitemaps are capped** by files, URLs and time.
* **Each site has a deadline**, `PAGELODE_SITE_TIMEOUT` (90 s); the site finishes with what it has and is marked `site_timeout`.

## Consequences

* Throughput is predictable per box; a timed-out site shows `site_timeout` as a null reason and can be recrawled.
* Some pages a patient crawler would get are missed. Each departure is listed in [GUIDE_SIGNALS](../guides/GUIDE_SIGNALS.md#crawl).

## Options considered

* **Follow the spec's retries**: rejected; slow sites set the run time.
* **Caps and a site deadline** (chosen).

## Evidence

* `998f6d9` "stop slow retries, cap sitemaps and per-site time" (2026-10-30).
