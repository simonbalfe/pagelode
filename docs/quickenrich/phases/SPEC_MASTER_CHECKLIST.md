# Master checklist

Brief index of every phase and its sub-phases with status. "Where are we." The client's requirements: [the QuickEnrich spec](../reference/quickenrich-crawl-spec.md).

**Status values:** `Not started` · `In progress` · `Blocked` · `Done (<short sha>)`.

**Pace:** optimized for speed.
- There are no formal review gates and no pull requests: work is pushed straight to `main`. A push to `main` publishes the images and deploys to the VPS and the crawler box; `make check` is the only gate.
- A sub-phase is done when its spec's exit checklist is ticked and `make check` is green.
- Quality comes from the code conventions in `CLAUDE.md`.
- No timelines.

## The phase workflow (one sub-phase at a time)

1. **MAP:** when a phase starts, write `phase-N/README.md`: its sub-phases, the focus of each, and why that order. Only the first gets a real spec; the rest are named placeholders.
2. **PLAN:** spec the current sub-phase only, `phase-N/SPEC_PHASE_<N><X>_<NAME>.md`, about a page.
3. **IMPLEMENT:** build against the spec, with a golden case for every rule fix and tests for the rules that must hold.
4. **CHECK AND SHIP:** `make check` green, push to `main`.
5. **UPDATE:** the worker ticks its spec and updates the phase README; only the orchestrator sets statuses in this file.
6. **REPEAT:** then spec the next sub-phase, from what this one taught.

Spec requirements and the sub-phase that builds each: [SPEC_CLIENT_PARITY](SPEC_CLIENT_PARITY.md).

A sub-phase that grows splits a level: `1b` becomes `1b1` and `1b2`. A fix to something a spec owns goes in that spec's Already shipped list. An open bug or fix goes in the phase it relates to, as a Scope row in the owning spec or a new sub-phase; platform work (infra, auth, cloud setup, deploys, databases) goes in the [Platform track](platform/README.md). GitHub issues are not used ([ADR 0019](../decisions/0019-fixes-in-their-phase-platform-track.md)).

## Phases

| Phase | Done when | Status |
|---|---|---|
| **Phase 1: Signal accuracy and coverage** | every kept signal is scored by the audit at `working` health on the latest batch, and the signals Tom added are scored the same way. | In progress |
| **Phase 2: 30M-site cloud run** | all ~30M sites in `all_company_crawl` are crawled and detected in the cloud, and the results are in QuickEnrich's warehouse. | Blocked |
| **Platform track** | Never: infra, auth, cloud setup, deploys and databases, as `PL<n>` items | In progress |

**Built before this map:** the PageLode fork cut to the spec; home page triage, link discovery and page crawl (spec phases 1 and 2); the rule detectors with rule-tagged evidence (spec 5.1 to 5.9); the LLM pass (spec 5.10); the HTTP API with batches; images on GHCR deployed to the VPS and the crawler box; the dashboard Worker.

Accuracy before scale: Tom sees accuracy first, so Phase 1 comes before the 30M run, and Phase 2 waits on the billing decision below.

## Decisions log

Each ADR and the sub-phase that made it, newest first. Index and status: [decisions/README.md](../decisions/README.md).

| ADR | Decision | Sub-phase |
|---|---|---|
| [0023](../decisions/0023-awards-llm-decision.md) | An LLM decision step adds award names on home, about and award pages, each verified by a verbatim quote (supersedes the no-LLM line of 0003) | 1b2 |
| [0022](../decisions/0022-award-names-from-short-lines.md) | Awards also come from short page lines that name an award with a year (partly supersedes 0003) | 1b2 |
| [0021](../decisions/0021-runs-save-themselves-through-r2.md) | Finished batches and audit runs save themselves through R2; the VPS loads them into Postgres | PL2 |
| [0020](../decisions/0020-proxy-only-after-a-block.md) | Company sites are fetched direct; the proxy is a fallback after a block | none (fix) |
| [0019](../decisions/0019-fixes-in-their-phase-platform-track.md) | Bugs and fixes live in the phase they relate to, platform work in a Platform track, and GitHub issues are not used | none (process) |
| [0018](../decisions/0018-gate-page-regexes-with-textmatch.md) | Whole-page regexes run only when their required literals are present | none (pre-map) |
| [0017](../decisions/0017-go-code-in-internal.md) | Go code lives in internal packages behind thin cmd binaries; no pkg/ | none (pre-map) |
| [0016](../decisions/0016-push-to-main-deploys.md) | A push to main publishes both images and deploys to the VPS and the crawler box | none (pre-map) |
| [0015](../decisions/0015-postgres-replaces-d1.md) | Signals, audit runs and saved batches live in self-hosted Postgres, not D1 | none (pre-map) |
| [0014](../decisions/0014-dashboard-is-one-worker.md) | The dashboard is one read-only Cloudflare Worker app, not served by the Go API | none (pre-map) |
| [0013](../decisions/0013-llm-through-subscriptions.md) | LLM calls run through Simon's subscriptions; no OpenRouter spend | none (pre-map) |
| [0012](../decisions/0012-audit-with-two-judges-and-golden-cases.md) | Accuracy is measured by two blind AI judges plus free golden-case checks | none (pre-map) |
| [0011](../decisions/0011-bound-each-site-over-spec-retries.md) | Bound each site's time instead of following the spec's retries | none (pre-map) |
| [0010](../decisions/0010-cut-signals-that-repeat-or-miss.md) | Drop a signal that repeats another, scores low, or QuickEnrich already holds | none (pre-map) |
| [0009](../decisions/0009-rule-tagged-evidence.md) | Every value carries rule-tagged evidence, and every null a reason | none (pre-map) |
| [0008](../decisions/0008-rules-first-then-llm.md) | Rules decide first; the LLM runs only where rules can't decide | none (pre-map) |
| [0007](../decisions/0007-crawl-output-is-files.md) | Crawl and detect output is JSONL or Parquet files plus zstd HTML, not a database | none (pre-map) |
| [0006](../decisions/0006-lightpanda-before-patchright.md) | Lightpanda renders a page before Patchright Chrome | none (pre-map) |
| [0005](../decisions/0005-one-node-browser-service.md) | Every browser runs in one Node browser service; the Go side drives none | none (pre-map) |
| [0004](../decisions/0004-fork-pagelode-for-the-spec.md) | Build on a fork of PageLode, cut down to the QuickEnrich spec | none (pre-map) |
| [0003](../decisions/0003-awards-precise-from-toms-list.md) | Awards come only from Tom's list, the dictionary and badges, always high confidence, with no LLM fallback | 1b |
| [0002](../decisions/0002-docs-follow-maestro-service.md) | Docs, agent rules, skills and the master and worker model follow maestro-service one to one | none (process) |
| [0001](../decisions/0001-adopt-phase-documentation-flow.md) | Work is tracked in `docs/phases/` (partly superseded by 0002) | none (process) |

## Now and Blocked

| State | Sub-phases | Detail |
| --- | --- | --- |
| Now | 1g, 1k, 2b1 | Rare signal sample; AI signals; the 1M crawl benchmark on the crawler box; human labels and audit records on one worker. Order and why: [phase-1/README.md](phase-1/README.md#why-this-order) |
| Next | 1i, then 1e | Rule recall; the second 10k run as soon as its spend is approved |
| Blocked on Simon | 1e | Approval to spend on the run (proxy and VPS time) and which LLM cost measure to report |
| Blocked on Simon | 2b2 | Billing: Simon's or QuickEnrich's GCP project, and approval to create any cloud resource |

## Phase 1: Signal accuracy and coverage

Done when: every kept signal is scored by the audit at `working` health on the latest batch, and the signals Tom added are scored the same way. Map and order: [phase-1/README.md](phase-1/README.md).

| Sub-phase | Delivers | Status |
|---|---|---|
| 1a Accuracy audit | Two blind AI judges per signal, free `verify` checks, scorecards with precision, recall and F1, runs saved and shown on the dashboard ([spec](phase-1/SPEC_PHASE_1A_ACCURACY_AUDIT.md)) | Done (f4e90de) |
| 1b Weak signal fixes | The weak signals the 10k batch audit found, fixed with a golden case each: awards (with Tom's award list), customer names, integration names, affiliate program, case studies, newsroom, shared-platform redirects; philanthropy dropped ([spec](phase-1/SPEC_PHASE_1B_WEAK_SIGNALS.md)) | In progress (1b2 done f58c3a1; scored by 1e) |
| 1h Rule precision | Rules still giving false positives, prices first ([queued](phase-1/README.md#1h-rule-precision)) | Done (15ded48) |
| 1f Human labels | Hand labels on the weak signals, so the AI judges are checked against people ([queued](phase-1/README.md#1f-human-labels)) | Not started |
| 1l Audit records | Every saved audit run fully describes the code and answers behind it ([queued](phase-1/README.md#1l-audit-records)) | Not started |
| 1i Rule recall | Rules that miss pages we already crawl ([queued](phase-1/README.md#1i-rule-recall)) | Done (17ac321) |
| 1e Second 10k run | Fresh 10k batch with the 1b and 1c changes, judged; LLM cost per 10k sites; dead sites by reason; a review sheet for Tom ([spec](phase-1/SPEC_PHASE_1E_SECOND_10K_RUN.md)) | Blocked (spend approval and the LLM cost measure) |
| 1g AI signal precision | The LLM-backed signals still under 70% precision ([queued](phase-1/README.md#1g-ai-signal-precision)) | In progress (round 1 53b9ddd; titles re-judge next) |
| 1j Judge disputes | Score judge disagreements and report agreement per signal ([queued](phase-1/README.md#1j-judge-disputes)) | Not started |
| 1k Rare signal sample | A software-heavy sample for signals the current sample barely tests ([queued](phase-1/README.md#1k-rare-signal-sample)) | In progress |
| 1c New signals | `domain_age`, `has_google_reviews` and `ad_library_ads` ([spec](phase-1/SPEC_PHASE_1C_NEW_SIGNALS.md)) | In progress (scored by 1e) |
| 1d Saved batches in the dashboard | The Batches tab reads saved batches from Postgres; the deploy also brings the header's detector version up to date ([spec](phase-1/SPEC_PHASE_1D_SAVED_BATCHES.md)) | Done (2efdcd8) |

Later in Phase 1, not split yet:
- A larger AI-judged audit across more sites.
- G2 data from the Bright Data G2 dataset instead of crawling.

## Phase 2: 30M-site cloud run

Done when: all ~30M sites in `all_company_crawl` are crawled and detected in the cloud, and the results are in QuickEnrich's warehouse. Map and order: [phase-2/README.md](phase-2/README.md).

| Sub-phase | Delivers | Status |
|---|---|---|
| 2a Cost cuts before scale | A token budget on the LLM pass and the cheapest model that holds precision ([cost research](../research/RESEARCH_COST.md#order-of-work)) | Not started |
| 2b1 Shard runner and 1M benchmark | Restart-safe `shards` runner streaming each 10k shard to R2 ([spec](phase-2/SPEC_PHASE_2B1_SHARD_RUNNER.md)); 10k test: 7 sites/s, resume ok. The 1M run waits on the list from Tom | In progress (7c38844) |
| 2b2 Cloud setup | Project, bucket and Batch job, each task one shard; RDAP and Wayback rate limits measured ([cloud research](../research/RESEARCH_CLOUD.md#steps)) | Blocked |
| 2c 1M-site pilot | 100 shards run, read through BigQuery, live, dead, parked and blocked rates measured (spec 1.1 step 3) | Not started |
| 2d Scale to 30M | Recrawl of blocked and errored sites, then runs of ~1M until all 30M are done (spec 1.1 step 7) | Not started |

## Platform track

Infra, auth, cloud setup, deploys and databases. Items and order: [platform/README.md](platform/README.md).

| Item | Delivers | Status |
|---|---|---|
| PL2 Automatic save | Finished batches and audit runs upload to R2, load into Postgres and clean up their local files ([spec](platform/SPEC_PLATFORM_PL2_AUTO_SAVE.md)) | Done (3ae05b4) |
| PL1 Postgres in place of D1 | `quickenrich-signals` and `quickenrich-scrapes` move from D1 to self-hosted Postgres behind Hyperdrive, with nightly backups to R2; the D1 databases are deleted once confirmed | Done (03493d0) |
