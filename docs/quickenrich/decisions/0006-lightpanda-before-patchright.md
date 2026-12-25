# Lightpanda renders a page before Patchright Chrome

Status: Accepted

Date: 2026-10-26 (PageLode), adopted in the crawl 2026-11-11.

## Context

* **Chrome is the expensive step**: many pages that need a render are JavaScript shells with no bot check, yet each took a headed Chrome slot.

## Decision

* **Lightpanda first, Patchright on failure**: the render stage tries Lightpanda, then Patchright when Lightpanda is blocked, thin, errored or still needs a render ([GUIDE_PIPELINE](../guides/GUIDE_PIPELINE.md#browser-order)).
* **Protected hosts skip Lightpanda**: hosts in `PAGELODE_PROTECTED_DOMAINS` or already routed to Patchright go straight to Chrome.
* **Separate queues**: Lightpanda has its own slots in the service and in Go.

## Consequences

* Fewer Chrome renders per site, so more sites per box.
* A Lightpanda success records no route or clearance; only Patchright does.
* `make setup` installs Lightpanda into `bin/`.

## Options considered

* **Chrome only**: rejected; costs a Chrome slot for every JavaScript shell.
* **Lightpanda only**: rejected; it does not pass bot checks.
* **Lightpanda then Patchright** (chosen).

## Evidence

* `7acf6ca` Lightpanda evaluation (2026-10-21) and `f3ca5f1` "add Lightpanda engine" from a 10,000-URL Common Crawl run (2026-10-26), both in PageLode.
* `dd74d85` "run Lightpanda in crawl" (2026-11-11).
