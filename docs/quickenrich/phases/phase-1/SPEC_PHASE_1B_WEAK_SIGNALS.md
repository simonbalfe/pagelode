# 1b Weak signal fixes

Status: In progress. Work ID `1b-weak-signals`. Parity: C10. `awards`, `customer_names`, `has_case_studies` and `has_testimonials` moved to [1b2](SPEC_PHASE_1B2_AWARDS_CUSTOMERS.md).

## Goal

Lift the signals the 10k batch audit scored weakest to `working` health, starting with Tom's priority, `awards`. Each fix narrows a rule rather than widening it: Tom prefers precise and limited over broad.

## Already shipped (do not rebuild)

| Piece | Where |
| --- | --- |
| Fixes from the first judge feedback | b7d51d9 |
| Integrations, certs, prices, industries and competitors | bbe7889 |
| Every Scope row below, with golden cases (awards 19, customer names 17, integration names 11, affiliate 6, case studies 13, newsroom 11, philanthropy 7, since removed) | adacbe9 |
| Redirect and parking host table tests in `internal/crawl/redirect_test.go` (the golden harness cannot reach the crawl) | fix-review-docs |
| Tom's Slack feedback: his list of 1,286 awards (`internal/detect/award_terms.csv`), a year required for awards in page text, every award high confidence, no LLM awards fallback, `does_philanthropy` dropped ([ADR 0003](../../decisions/0003-awards-precise-from-toms-list.md)); awards golden cases now 26 | 1b-tom-feedback |

## Scope

| Signal | Problem | Fix |
| --- | --- | --- |
| `awards` | Lowest F1 in the 10k batch; misses most named awards; medium-confidence finds were mostly wrong (Tom) | Names only from badges, the dictionary and Tom's award list, never from free-text sentences; a year required in page text; only high confidence reported |
| `customer_names` | Too broad | Only from client, customer and case study pages (Tom) |
| `integration_names` | Found on 14 of 6,409 live sites in the 10k batch | Skip source pages whose path contains `apps` or that name system integration (Tom); recheck after the fix |
| `has_affiliate_referral_reseller_program` | False positives from anchors and partners page text | Count only high-confidence proofs (Tom) |
| `has_case_studies` | Misses most case study pages | A "Case studies" or "Success stories" heading followed by 2 or more distinct subheadings counts (`case_studies.section_headings`); `/portfolio/` dropped from the sitemap story roots; "read the story" dropped from story buttons |
| `has_newsroom` | Misses most newsrooms | More press paths and anchors (French, Italian, Czech, "in the press", "press coverage", "media relations"); an own link with a newsroom path segment such as `/about/press-releases/` counts at medium confidence; "library" and "catalog" anchors denied |
| Redirects to a shared platform | A site redirecting to `linktr.ee` or `expireddomains.com` is detected as that platform | Link-in-bio hosts are `redirected_unrelated` (`live.link_in_bio`); domain marketplaces such as `expireddomains.com` are parked. Covered by table tests in `internal/crawl`, not golden cases |
| Redirects to a domain marketplace | Parked domains redirecting to `atom.com` inherit its links and score `has_mcp` and `has_api_docs` (9 of 14 and 9 of 26 such sites in an earlier sample); `atom.com` is not in the parking host table | Add `atom.com` to `parkingHosts` in `internal/crawl/parked.go` with a table test, then recrawl the affected sites and compare. Open |

## Out of scope

- Franchise as a size signal and hiring volume from open jobs (Mitchell Keller): Tom said skip; listed under [Dropped signals](../../guides/GUIDE_SIGNALS.md#dropped-signals).
- New signals: 1c.
- `does_philanthropy`: Tom said skip it twice (Nov 9 and Nov 17); dropped in 1b-tom-feedback, listed under [Dropped signals](../../guides/GUIDE_SIGNALS.md#dropped-signals).

## Invariants the tests hold

- Every detect rule change has a golden case in `internal/audit/golden.json`; `quickenrich-audit verify` passes.
- Crawl rules the golden harness cannot reach (link-in-bio and parking hosts) have a table test in `internal/crawl`.
- A value set to true carries a proof naming its `rule` and the exact `matched` trigger.

## Exit checklist

- [x] Each row in Scope fixed, with its golden case (redirects: table test), except the domain marketplace row
- [ ] `atom.com` redirects classed as parked, with a table test
- [x] Deviations from the spec recorded in [GUIDE_SIGNALS](../../guides/GUIDE_SIGNALS.md#deviations-from-the-spec)
- [ ] The [1e run](SPEC_PHASE_1E_SECOND_10K_RUN.md) shows each scoped signal at `working` health, or this spec says why not
- [x] `make check` green, pushed to `main`
- [ ] C10 set in the parity file; phase README and master checklist updated
