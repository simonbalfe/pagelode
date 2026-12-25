# Bugs and fixes live in the phase they relate to, platform work in a Platform track, and GitHub issues are not used

Status: Accepted

## Context

* **Open work sat in three places**: sub-phase rows, a catch-all Phase 3 "Fixes and chores", and 13 GitHub issues no agent reads at the start of a session. Example: the `atom.com` parking redirect bug was a GitHub issue while the redirect fixes it belongs with were in the 1b spec.
* **Infra had no home**: Postgres in place of D1 was row 3a of the catch-all phase, beside signal fixes.

## Decision

* **A bug or fix goes in the phase it relates to**: an open Scope row and exit item in the owning spec, or a new sub-phase in that phase's README and the master checklist.
* **Platform work goes in the Platform track**: infra, auth, cloud setup, deploys and databases are `PL<n>` items in `docs/phases/platform/README.md`, each with a spec `SPEC_PLATFORM_PL<N>_<NAME>.md` when it needs one.
* **No GitHub issues**: the 13 open issues were audited against the code, moved into Phase 1 or dropped as stale, and closed. Phase 3 is removed; 3a is now PL1.

## Consequences

* Every open item is found from the master checklist, the one file every session reads.
* A fix is scored and shipped with the sub-phase whose signals it touches.
* Partly supersedes [0002](0002-docs-follow-maestro-service.md) where it lists "a Phase 3 fix line" as a home for open work.

## Options considered

* **Keep GitHub issues beside the phases**: rejected; two lists drift, and agents read only the docs.
* **Keep Phase 3 for fixes**: rejected; a fix detached from its phase is not scored with it.
* **Platform work inside the phase that needs it**: rejected; infra serves several phases.
* **Fixes in their phase, infra in a Platform track** (chosen), as in maestro-service.
