# 1b2 Awards, customers, case studies and testimonials

Status: In progress. Work ID `1b2-awards-customers`. Parity: C10. Decisions: [ADR 0022](../../decisions/0022-award-names-from-short-lines.md), [ADR 0023](../../decisions/0023-awards-llm-decision.md).

## Goal

Lift `awards`, `customer_names`, `has_case_studies` and `has_testimonials` toward `working` precision (80% or more) on the free scoring loop, without new LLM calls. Split from [1b](SPEC_PHASE_1B_WEAK_SIGNALS.md), which owned these signals before.

## How it is scored

- The free loop: `pagelode-quickenrich detect` on the `model-ladder` corpus (2,081 live sites), then `quickenrich-audit check` against its agreed judge answers.
- Rules are tuned on even `company_id` sites only; the odd half is the held-out score.
- A second held-out check: the `batch10k-fixed-20261117` corpus, scored only on sites not in the `model-ladder` set.

## Already shipped (do not rebuild)

| Piece | Where |
| --- | --- |
| Awards badge guards, customer name cleanup, case study card links and subheadings (the first nine Scope rows) | 63245a9, b118ce7 |
| Award lines, titled case studies, review card testimonials, self-serve customer pages | 0dd3e60 |

## Scope

| Signal | Problem | Fix |
| --- | --- | --- |
| `awards` | Generic alternate phrasings on Tom's list ("five star", "top employers") matched ordinary text | Generic alternates in `genericAwardPhrasings` are not loaded; the main list name still matches |
| `awards` | Jury photos, nominations, shortlists and "powered by" logos read as awards | A badge naming a jury, judges, a nomination, a shortlist, a sponsor or "powered by" is skipped (`awardBadgeSkip`) |
| `awards` | One-word list terms ("Clio", "Chambers") matched vendor logos | A one-word list term in a badge needs an award cue: award, winner, honoree, finalist, gold, silver, bronze, ranked, best, top or a year (`awardBadgeCue`) |
| `awards` | Named badges such as "most wonderful time of the year" or "coc horizontal badge award" | An "of the year" name ending in a calendar noun (time, event, night, season) and a name holding image words (badge, logo, icon, seal) are dropped |
| `customer_names` | Reviewer profile photos ("Photo de profil de Marie L.") read as customers | Profile photo, avatar and "first name plus initial" alts are rejected (`personAlt`) |
| `customer_names` | Logo file names the page never names (timestamped CMS uploads) | A file name counts only when the same name appears in the page text; leading 6+ digit timestamps are dropped |
| `customer_names` | Story link titles were lowercased, so "How Acme uses ..." never matched | Story link text keeps its case; a leading "Customer story" or "Case study" label is skipped; "How <vendor> helped ..." and button text ("Read the success story") are not customer names |
| `has_case_studies` | "Learn more" links on pages misclassed as case studies (home, careers) | `case_studies.card_links` counts only on a page whose address is a story or project index (`storyIndexPage`) |
| `has_case_studies` | Problem and solution sections, or newsletter and contact blocks, counted as stories | Generic subheadings are not stories (`genericStoryTitle`) |
| `awards` | Tom's list caps recall at about 11%; most claims are local awards written as a short line | Short lines naming an award with a year are read with the named badge rules (`awards.named_line`, ADR 0022) |
| `has_case_studies` | Pages listing "Case study: <name>" titles without story links were missed | 2 or more titled stories count (`case_studies.titled_stories`) |
| `has_testimonials` | Review cards and widget quotes outside a `testimonial` class were missed | A review card class with a quote of 8 or more words counts (`testimonials.review_card`) |
| `customer_names` | Customer service pages and directory listings read as customer lists | Self-serve customer pages are not customer pages (`customerSelfServe`); bracketed alts are not names |
| `awards` (round 2) | A third opinion (claude-code/opus) on every odd-half false positive and miss found 17 of 33 false positives were detector errors: car listings, person awards, contests the site hosts, review headlines | A year alone is no award cue; honorific, semi-finale, grant and person-title lines and badges skipped; weak-only names dropped; list names the dictionary defines need its context |
| `awards` (round 3) | Rules cap recall near 20%; 61 odd-half misses were real awards | An LLM decision on home, about and award pages adds at most 5 verified names (`llm.awards`, `decide_awards.go`), dropping names with no award body, over 8 words, covered by a rule name, or quoting a client's award, a student contest or a ranking sales promise (`notCompanyAward`); judged precision 80% to 82% (even) and 53% to 60% (odd), recall 21% to 30% and 17% to 24% on the 486 sites with award words |
| `customer_names` (round 2) | Rules reach about 10% recall; the LLM decision saw only the first 6000 chars, mostly paragraphs | Short name lines first, budget 9000 chars; product feature pages (client management, customer operations) are not customer pages |

## Adjudication

- `data/audits/model-ladder-adjudication/` (local, for 1f): `awards-odd.jsonl` and `.csv`, `awards-even.jsonl`, `customer-names-llm-fp.jsonl`; one row per false positive or miss with the third opinion and a verdict (`detector_wrong`, `judge_wrong`, `detector_miss`, `unclear`).
- Tom's partner tiers (Google Premier Partner, Meta Business Partner) stay: they are on his list, though the judges and the third opinion call them not awards.

## Out of scope

- Changing the judges' questions in `internal/audit/definitions.json`.
- Award names inside sentences longer than 140 characters: [ADR 0003](../../decisions/0003-awards-precise-from-toms-list.md) stands for them.
- Case study pages for the LLM customer decision: tried, precision fell to 45% (project and portfolio names), so only client, customer and case study URLs feed it.
- An LLM awards decision (round 3): first tried and held back, then shipped on the master's call with a post-filter; see the Scope row and [ADR 0023](../../decisions/0023-awards-llm-decision.md). The first try: On the 486 sites with award words, recall rose from 21% to 30% (even) and 17% to 25% (odd), judged precision went 80% to 77% (even) and 53% to 58% (odd), adjudicated 94% to 96% and 91% to 88%. It missed the rule of judged precision at or above rules-only on both halves; most even-half losses are real awards the judges left out. Opus rows in `data/audits/model-ladder-adjudication/awards-llm-fp.jsonl`.

## Invariants the tests hold

- Every rule fix has a golden case in `internal/audit/golden.json`; `quickenrich-audit verify --golden-only` passes.
- A true value carries a proof naming its `rule` and the exact `matched` trigger.

## Exit checklist

- [x] Each Scope row fixed with its golden case
- [x] Even, odd and second held-out scores recorded in the ship report
- [x] GUIDE_SIGNALS updated for each changed signal
- [x] `make check` green, pushed to `main`
- [ ] `awards` at `working` on the held-out half: blocked on human labels (1f); the judges list fewer, differently worded awards per site than the rules find
- [x] `customer_names` recall through the LLM decision, scored with `detect --llm`
