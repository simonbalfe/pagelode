# Client parity

Every requirement in Tom's spec, and the sub-phase that builds it. Source: [the QuickEnrich spec](../reference/quickenrich-crawl-spec.md). Where the build departs from the spec on purpose, the departure is in [GUIDE_SIGNALS](../guides/GUIDE_SIGNALS.md#deviations-from-the-spec).

**How it is used:** a spec takes its rows by id (for example "covers C9") and the row's status is set to the spec's status when it ships. A row with no sub-phase is unplaced; place it when its phase is mapped. Add a row when Tom or a buyer asks for something new; never delete one, mark it `Won't build` with the reason.

**Status values:** `Not started` · `In progress` · `Done (<sub-phase>)` · `Won't build (<reason>)`. Work built before the phase map is `Done (built)`.

## Build order (spec 1.1)

| Id | Requirement | Spec | Sub-phase | Status |
|---|---|---|---|---|
| C1 | Schema and storage: sites, links, pages, attributes and evidence | 1.1 step 1, 2 | Built | Done (built) |
| C2 | Home page triage: live, redirected, parked, JS-rendered, bot-protected, Cloudflare | 1.1 step 2, 3 | Built | Done (built) |
| C3 | A real job queue instead of polling the table | 1.1 step 2 | Built (HTTP API batches) | Done (built) |
| C4 | Pilot on 10,000 random sites: live, dead, parked and blocked rates, pages per type, fetch times, storage per site | 1.1 step 3 | Built (the 10k batch) | Done (built) |
| C5 | Link discovery, page-type matching and page crawl | 1.1 step 4, 4 | Built | Done (built) |
| C6 | Hand-check page-type matches on 200 sites | 1.1 step 4 | Unplaced | Not started |
| C7 | Rule detectors for sections 5.1 to 5.9, with evidence | 1.1 step 5, 5 | Built | Done (built) |
| C8 | LLM classification pass | 1.1 step 6, 5.10 | Built | Done (built) |
| C9 | Precision per attribute on labelled sites (AI judges stand in for hand labels) | 1.1 step 5 | 1a | Done (1a) |
| C10 | Every kept attribute precise enough to ship | 1.1 step 5 | 1b, scored by 1e | In progress |
| C11 | Attributes Tom and buyers added beyond the spec | none | 1c, scored by 1e | In progress |
| C12 | LLM pass sized by pilot cost | 1.1 step 6 | 2a | Not started |
| C13 | Scale out in batches of ~1M sites | 1.1 step 7 | 2c, 2d | Not started |
| C19 | LLM cost per 10,000 sites, measured on a real run (Tom, Slack Nov 12 and Nov 18) | none | 1e | Not started |

## Crawl operations (spec 4.5 and 7)

| Id | Requirement | Spec | Sub-phase | Status |
|---|---|---|---|---|
| C14 | Run every crawl from one fixed US region | 7 | 2b2 | Not started |
| C15 | At most 20 concurrent requests per host across the fleet | 4.5 | Later in Phase 2 | Not started |
| C16 | A raw HTML retention policy | 7 | Later in Phase 2 | Not started |
| C17 | `g2_category` from an outside source | 7 | Later in Phase 1 (Bright Data G2 dataset) | Not started |
| C18 | `has_google_maps_reviews` | 6 | 1c | Won't build (imprecise; replaced by `has_google_reviews`) |
