# Docs, agent rules, skills and the master and worker model follow maestro-service one to one

Status: Accepted, partly superseded by 0019

Date: 2026-11-20.

## Context

* **Two systems for one person**: Simon runs maestro-service and this repo side by side in Herdr. The 0001 flow copied maestro's phases only in part: QE-NNNN backlog rows instead of sub-phase specs, flat reference docs (`signals.md`, `operations.md`), and no handoffs, skills or master agent. An agent moving between the repos had to learn two ways to track work.
* **Rules not loaded**: the agent rules lived only in `AGENTS.md`, which Claude Code does not read, so a Claude session here started without them.

## Decision

* **Same docs layout as maestro-service**: `docs/reference/`, `research/RESEARCH_*`, `guides/GUIDE_*`, `phases/` (master checklist, client parity, phase maps, `SPEC_PHASE_<N><X>_<NAME>.md`), `decisions/` with an index and template, `handoffs/`, `spikes/`, and `reviews/` with its first file.
* **No QE rows**: open work is a sub-phase row, a scope row in its spec, a "Later in Phase N" line, or a Phase 3 fix line. Every QE row was moved to one of these.
* **Agent rules from one source**: `.rulesync/rules/overview.md` and `.rulesync/skills/` generate `CLAUDE.md`, `AGENTS.md` and the skills with `make agents`; the generated files are gitignored.
* **Same workflow**: the six-step phase workflow, push to `main` with `make check` as the only gate, one master in the main checkout and one worktree, Herdr space and `Work: <slug>` trailer per sub-phase.

## Consequences

* The reference doc names change: `spec.md` is in `reference/`, `cloud.md` and `cost.md` are research, `signals.md`, `pipeline.md` and `operations.md` became guides, with the audit, data output, deploy and dashboard split out.
* `scripts/docs-verify.ts` checks links only; the QE row checks are gone.
* A fresh worktree needs `make agents` before an agent starts in it.

## Options considered

* **Keep the 0001 hybrid**: rejected; two systems for the same person and the same agents.
* **Copy maestro's system one to one** (chosen): Simon's request.
