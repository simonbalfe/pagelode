# Rules decide first; the LLM runs only where rules can't decide

Status: Accepted

Date: 2026-10-28, narrowed through 2026-11-10.

## Context

* **30M sites**: an LLM call per attribute per site would dominate cost and time ([RESEARCH_COST](../research/RESEARCH_COST.md)).
* **Rules are checkable**: a rule names its trigger; an LLM answer is a judgment that must be verified.

## Decision

* **Rules run first**: detectors set every value they can, with evidence.
* **The LLM pass is optional and gated**: only with `--llm`, never for dead, parked, blocked or unrelated-redirect sites, and classification skips attributes that already have a `high` rule finding.
* **Move a field to a rule when one can do it**: `is_saas` became a rule on 2026-11-10; the extraction fallback asks only when a keyword cue is on the page.

## Consequences

* A rules-only run costs nothing in LLM spend and still fills most columns.
* LLM answers rank below code, link and text methods in `Findings.Set`.
* Fields such as `business_model` and customer industries stay LLM-only.

## Options considered

* **LLM for every attribute**: rejected; cost at 30M and no exact trigger to check.
* **Rules only**: rejected; some spec fields (business model, customer sizes) have no reliable rule.
* **Rules first, LLM gap-fill** (chosen).

## Evidence

* `10d2a76` "phase 3 attribute detection with an optional OpenRouter pass" (2026-10-28).
* `619b686` gated extraction fallback with verbatim quote checks (2026-11-09).
* `c35572a` "is_saas becomes a rule" (2026-11-10).
