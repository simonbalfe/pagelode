# Accuracy is measured by two blind AI judges plus free golden-case checks

Status: Accepted

Date: 2026-11-06, extended 2026-11-09.

## Context

* **Spec 1.1 asks for 200 hand-labelled sites**: labelling 66 attributes on 200 sites by hand for every rule change is too slow.
* **One judge has its own bias**: a single model's answer is not a label.

## Decision

* **Two blind judges from different vendors** answer each signal; Go compares their agreed answer with the detector. When they disagree, the item is not scored.
* **Free checks run on every rule change**: `verify` runs the golden cases and checks each proof against its page, with no model calls.
* **Every rule fix adds a golden case**.

## Consequences

* Scores come from AI labels; hand labels are needed to check the judges (issue #1).
* Dropped disputes bias scores toward easy sites (issue #4).
* Judge cost is real: one deep run was $72.45 (issue #3), which led to [0013](0013-llm-through-subscriptions.md).

## Options considered

* **Hand labels only**: rejected; too slow per change.
* **One AI judge**: rejected; no second opinion to drop its errors.
* **Two judges plus golden cases** (chosen).

## Evidence

* `92c0d1c` "add signal accuracy audit" (2026-11-06).
* `619b686` "add audit verify" with 32 golden cases (2026-11-09).
* Issues #1, #3, #4.
