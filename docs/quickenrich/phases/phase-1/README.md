# Phase 1: Signal accuracy and coverage

Done when: every kept signal is scored by the audit at `working` health on the latest batch, and the signals Tom added are scored the same way.

**Why this phase first:** Tom judges the build by accuracy before scale. A 30M run is worth paying for only once the signals score well, and the spec asks for precision per attribute on hand-checked sites before scaling out ([the spec](../../reference/quickenrich-crawl-spec.md), section 1.1 steps 4 to 7).

## Sub-phases

| # | Sub-phase | Focus | Spec | Status |
|---|---|---|---|---|
| 1a | Accuracy audit | Two blind AI judges per signal, free `verify` checks, scorecards with precision, recall and F1, runs saved and shown on the dashboard | [Spec](SPEC_PHASE_1A_ACCURACY_AUDIT.md) | Done (f4e90de) |
| 1b | Weak signal fixes | The weak signals the 10k batch audit found, each fix with a golden case | [Spec](SPEC_PHASE_1B_WEAK_SIGNALS.md) | In progress |
| 1b2 | Awards, customers, case studies, testimonials | Precision of `awards`, `customer_names`, `has_case_studies` and `has_testimonials` on the free loop, split from 1b | [Spec](SPEC_PHASE_1B2_AWARDS_CUSTOMERS.md) | In progress |
| 1h | Rule precision | Rules still giving false positives, prices first; 1h1 prices and subscriptions | [1h1 spec](SPEC_PHASE_1H1_PRICE_PRECISION.md) | In progress (1h1 done) |
| 1f | Human labels | Hand labels on the weak signals, so the AI judges are checked against people | Placeholder | Not started |
| 1l | Audit records | Every saved audit run fully describes the code and answers behind it | Placeholder | Not started |
| 1i | Rule recall | Rules that miss pages we already crawl | [Spec](SPEC_PHASE_1I_RULE_RECALL.md) | Done |
| 1i2 | Crawl gaps | Fetch the reviews, testimonials and news pages that hold evidence the crawl skipped | [Spec](SPEC_PHASE_1I2_CRAWL_GAPS.md) | Done |
| 1i3 | Rare signal recall | ATS vendors, academies, persona pages, API docs and app mentions the rules missed | [Spec](SPEC_PHASE_1I3_RARE_RECALL.md) | Done |
| 1e | Second 10k run | A fresh 10k batch with the 1b and 1c changes, judged, with LLM cost per 10k sites, dead sites by reason and a review sheet for Tom | [Spec](SPEC_PHASE_1E_SECOND_10K_RUN.md) | Blocked (spend approval and the LLM cost measure) |
| 1g | AI signal precision | The LLM-backed signals still under 70% precision | [Spec](SPEC_PHASE_1G_AI_SIGNAL_PRECISION.md) | Done, `icp_titles` open |
| 1j | Judge disputes | Score the items the two judges disagree on, and report agreement | Placeholder | Not started |
| 1k | Rare signal sample | A software-heavy sample for signals the current sample barely tests | Placeholder | Not started |
| 1c | New signals | `domain_age`, `has_google_reviews`, `ad_library_ads`, scored on the 1e run | [Spec](SPEC_PHASE_1C_NEW_SIGNALS.md) | In progress |
| 1d | Saved batches in the dashboard | The Batches tab reads saved batches from Postgres | [Spec](SPEC_PHASE_1D_SAVED_BATCHES.md) | Done (2efdcd8) |

## Why this order

1. **1a first.** No signal can be fixed or added with confidence until it can be scored.
2. **1b before more signals.** Tom sees accuracy first, so a weak signal costs more than a missing one.
3. **1c beside 1b.** New signals reuse the audit and are scored the same way. They live in their own detector files, so a second worker can build them at once; only `internal/detect/attributes.go`, `registry.go` and `internal/audit/definitions.json` are shared, each gaining a line.
Open work, highest priority first (rows above are in this order):

4. **1b's `atom.com` row.** Tiny and free, and it must be in the 1e crawl.
5. **1h Rule precision.** Free: retested with `quickenrich-audit check`, no judges. Tom ranks precision first, and landing it before 1e lets the paid run score it.
6. **1f Human labels and 1l Audit records, beside 1h.** One worker on the audit tool (`internal/audit`, `cmd/quickenrich-audit`), so no file clashes with 1h's detectors. No signal can reach `working` without labels; Simon's labelling time is the only cost. 1l makes 1e's saved run fully describe its code.
7. **1i Rule recall after 1h.** Free, but it edits the same detector files, and precision comes before recall.
8. **1e Second 10k run.** Scores 1b, 1c and whatever of 1h and 1i has landed, in one paid run. It runs as soon as Simon approves the spend; the free work above goes first only while that wait lasts.
9. **1g AI signal precision.** Needs LLM runs; uses 1e's batch to measure run-to-run noise and 1f's labels to check the result.
10. **1j Judge disputes.** Needs 1f's labels to score the disputes.
11. **1k Rare signal sample.** A new crawl and judged run, worth paying for once the fixes are scored.
12. **1c is waiting on 1e; 1d waits on Simon** (migration 0002 and the dashboard deploy) and on [PL1](../platform/README.md), which comes first on the Platform track.

## Queued sub-phases

Brought in from the GitHub issues, checked against the code ([ADR 0019](../../decisions/0019-fixes-in-their-phase-platform-track.md)). Figures are from the 20261110-deep audit unless noted. Each gets a spec when it is next.

### 1f Human labels

- **Problem:** the latest audits have no human labels, so every precision figure is one AI grading another.
- **Still open:** there is no label command; `quickenrich-audit` has `run`, `verify`, `score`, `check` and `save`.
- **Work:** add a label step; label run 20261110-deep: every disputed site, about 30 flagged and 30 random per weak signal, starting with `is_saas`, `is_ai_native`, `industries_of_customers`, the prices and `has_newsroom`; re-score and save the run.
- **Done when:** each weak signal has at least 5 labels and a judge-vs-human accuracy figure.

### 1g AI signal precision

- **Problem:** `integration_names` 50% precision (n=1), `industries_of_customers` 68% precision and 42% recall; the "Never guess" line in the classify prompt moved `business_model` from 91/84 to 86/81.
- **Already settled:** `awards` no longer uses the LLM ([ADR 0003](../../decisions/0003-awards-precise-from-toms-list.md)); `does_philanthropy` and `company_sizes_of_customers` are gone; the nullable enum schema is decoded, so Claude models classify.
- **Work:** repeat detection on the 443 saved sites to measure run-to-run noise; try a stronger model on these fields and compare cost per site; scope "Never guess" to yes/no fields.
- **Cost:** LLM runs on Simon's subscription; ask before each.

### 1h Rule precision

- **Split:** 1h1 prices; 1h2 page and widget signals ([spec](SPEC_PHASE_1H2_PAGE_PRECISION.md)).
- **Problem:** false positives left after the 2026-11-10 fixes.

| Rule | Signal | Right | Wrong |
|---|---|---|---|
| `pricing.plan_card_price` | `highest_price_amount` | 1 | 4 |
| `certs.text` | `certs` | 9 | 7 |
| `reviews.vendor_asset` | `has_reviews` | 8 | 5 |
| `blog.sitemap_lastmod` | `blog_last_post_date` | 1 | 5 |
| `case_studies.story_links` | `has_case_studies` | 3 | 4 |

- **Already settled:** `booking.anchor` no longer exists; prices gained a recurring-card rule and a one-off unit filter, and case studies changed in 1b, so recheck both before changing them.
- **Decide first:** whether the price columns mean recurring plan prices only or any entry price; align the rule with the judge question.
- **Work:** read the evidence in `results.jsonl` per rule, tighten it, add a golden case per fix, retest with `quickenrich-audit check` (no judge calls) against a baseline run kept with `--keep` or pulled back with `restore`.

### 1i Rule recall

- **Problem:** 294 of 362 misses were on pages we already had. Recall: `has_case_studies` 11%, `has_subscriptions` 14%, `has_knowledge_base` 17%, `has_affiliate_referral_reseller_program` 17%, `has_academy` 0%, `has_booking_calendar` 26%, `has_reviews` 46%.
- **Still open:** page-type keywords in `internal/links/keywords.go` are English only except careers and case studies.
- **Work:** read the rule misses in `results.jsonl` per signal and add rules with golden cases; add the main languages to the keywords; retest with `quickenrich-audit check` against a kept or restored baseline run.

### 1j Judge disputes

- **Problem:** an item the two judges disagree on is dropped (287 items, 40 of them `business_model`), which biases scores toward easy sites; no agreement figure is reported.
- **Work:** send disputes to a third model or to 1f's labels and score them; report Cohen's kappa per signal, precision by confidence, and yield per 1,000 sites; measure whether the AI page picker finds better evidence than keyword hints (71% of its picks had no keyword match).

### 1k Rare signal sample

- **Problem:** the sample is mostly small local businesses, so these had 0 to 4 scored items: `has_persona_pages`, `has_dpa`, `has_mcp`, `ats_vendor`, `has_academy`, `is_parked_domain`, `has_comparison_pages`, `is_saas`, `is_ai_native`, `has_free_trial`, `has_api_docs`.
- **Work:** build a software-heavy input list plus enough parked domains; crawl it; `quickenrich-audit run --only <signals> --flagged <n>` with a larger `--flagged`.
- **Cost:** a crawl and judged run; ask before it.

### 1l Audit records

- **Problem:** two 2026-11-10 runs are saved with `git_dirty`, and a rescore from saved judge answers cannot be saved as a run.
- **Already settled:** the tracker and `audit publish` are gone (Postgres, [ADR 0015](../../decisions/0015-postgres-replaces-d1.md)); batches and audit runs save themselves to R2 and Postgres ([PL2](../platform/README.md)).
- **Work:** make `quickenrich-audit run` warn or refuse on a dirty build; add a saved rescore run type.

## Later in Phase 1, not split yet

- A larger AI-judged audit across more sites.
- G2 data from the Bright Data G2 dataset instead of crawling.

When one of these becomes next, it gets a letter here and in the master checklist, then a spec.
