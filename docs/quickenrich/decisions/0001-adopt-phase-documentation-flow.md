# Adopt the phase documentation flow

Status: Partly superseded by 0002 (the QE row tracker and the reference doc names)

Date: 2026-11-17.

## Context

* **No tracker**: open work lived in chat, D1 `next_step` notes and memory, so nothing showed what was next or what state it was in.
* **Rule against TODO lists**: `AGENTS.md` banned work tracking in docs, so there was nowhere to put it.

## Decision

* Work is tracked in `docs/phases/`, the same flow as maestro-service.
* `docs/phases/SPEC_MASTER_CHECKLIST.md` lists the phases with their status, the decisions log, and the Backlog table of rows not yet in a sub-phase.
* `docs/phases/phase-N/README.md` lists its sub-phases (`placeholder`, `specced`, `building`, `review`, `done`) and the rows it owns.
* A row has a `QE-NNNN` id, a title and a state: captured, researching, decided, backlog, planned, specced, building, review, merged, live, dropped. A row moves forward and is never deleted.
* One dated ADR per decision in `docs/decisions/NNNN-<slug>.md`.
* `make docs-verify` runs `scripts/docs-verify.ts`: unique row ids, valid states and statuses, and relative links that resolve.

## Consequences

* The reference docs (`spec.md`, `signals.md`, `pipeline.md`, `operations.md`, `cloud.md`, `cost.md`) still describe how the code works now; status never goes in them.
* Accuracy numbers stay in D1 and the dashboard; rows name the problem, not the score.

## Options considered

* **D1 `signals` table as the tracker**: rejected; it covers signals only, not dashboard, infra or audit work.
* **GitHub issues**: rejected; maestro-service dropped them for docs rows that agents read and edit in the same change.
