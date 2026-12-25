# Every value carries rule-tagged evidence, and every null a reason

Status: Accepted

Date: 2026-10-31.

## Context

* **Values could not be explained**: on the first 10k batch, false positives on Partners, Integrations and Case Studies pages could not be traced to the branch that set them.
* **A null meant several things**: page not fetched, site timed out, LLM not run, or lookup not built.

## Decision

* **Every proof names its rule and trigger**: `rule` is `<topic>.<rule>`, one per detection branch, and `matched` is the exact trigger; link proofs add the source page, page type and region.
* **Every null gets a `null_reason`**: such as `required_page_not_fetched`, `site_timeout`, `llm_not_run`.
* **A true value always has a proof**: a code convention, checked by the audit's `verify`.

## Consequences

* The dashboard and the audit show why each value is set, and `verify` checks each proof against the page.
* A new detection branch needs its own rule name.

## Options considered

* **Spec evidence only (`url` and snippet)**: rejected; it does not say which branch fired.
* **Rule-tagged evidence** (chosen).

## Evidence

* `42df597` "explain every value with rule-tagged evidence and tighten page rules" (2026-10-31).
