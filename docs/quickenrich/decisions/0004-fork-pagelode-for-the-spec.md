# Build on a fork of PageLode, cut down to the QuickEnrich spec

Status: Accepted

Date: 2026-10-28.

## Context

* **A crawler already existed**: Tom's spec asks for home page triage, link discovery, a page crawl and attribute detection over 30M sites. PageLode, Simon's own Go scraper, already had the hard parts: a TLS-fingerprinted HTTP client, anti-bot detection, a browser service, CapSolver and proxy rotation.
* **PageLode does more than the spec**: Google search, email finding, endpoint discovery, a River queue on Postgres and agent browser sessions, none of which the spec asks for.

## Decision

* **Fork PageLode and strip it to its fetch and browser engine**: the `upstream` remote points at the PageLode checkout; the fork keeps fetch, browser and signatures and adds triage, links, crawl and detect on top.
* **The crawler stays Go**: it inherits PageLode's Go engine; Node is used only where a browser runs ([0005](0005-one-node-browser-service.md)).
* **The spec is the requirements source**: anything PageLode had that the spec doesn't ask for is removed; every departure is listed in [GUIDE_SIGNALS](../guides/GUIDE_SIGNALS.md#deviations-from-the-spec).

## Consequences

* The first working pipeline shipped the same day as the import.
* `internal/fetch` and `internal/browser` diverge from PageLode; a fix there is copied by hand, never merged.
* Later cleanups removed what the fork no longer used (Gemini, batch LLM mode, explore and capture routes, identity persistence).

## Options considered

* **Write a new crawler**: rejected; it would rebuild anti-bot handling PageLode already had.
* **Import PageLode as a library**: not taken; the reason was not recorded.
* **Fork and cut down** (chosen).

## Evidence

* `6a24b0c` import of the PageLode tree, fork point `c01856f` (2026-10-26).
* `10d2a76` "implement the QuickEnrich crawl and attribute detection pipeline" (2026-10-28).
* `5ce07a0`, `dd74d85`: later removals of PageLode features.
