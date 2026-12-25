# 1a Accuracy audit

Status: Done (f4e90de). Work ID `1a-accuracy-audit`. Parity: C9.

Built before this map; this spec records what shipped so later sub-phases build on it.

## Goal

One answer per signal to: how often is the detector right? The spec asks for precision per attribute on hand-labelled pilot sites before scaling out (section 1.1 step 5). Two blind AI judges stand in for hand labels, so any signal can be scored on any batch.

## Already shipped (do not rebuild)

| Piece | Where |
| --- | --- |
| One versioned question per attribute; `quickenrich-audit` refuses to start without one | `internal/audit/definitions.json` |
| Sampling and a frozen crawl subset | `internal/audit/plan.go`, `corpus.go` |
| Judge evidence from the stored crawl, with fresh fetches as a fallback, and an AI page picker | `internal/audit/bundle.go`, `fresh.go`, `pick.go` |
| Two blind judges, compared with the detector | `internal/audit/judge.go`, `compare.go` |
| Judges through OpenRouter or the local `claude` and `codex` CLIs | `internal/llm/claudecode.go`, `codex.go` (b1361f9) |
| Free per-value and per-rule checks, with a golden case per rule fix | `quickenrich-audit verify`, `internal/audit/verify*.go`, `golden.json` |
| Scorecards: precision, recall, F1 and health per signal | `internal/audit/score.go` |
| Runs saved with their prompts and git commit, shown on the dashboard with an F1 column | `quickenrich-audit save`, `scripts/audit-save.sh`, `dashboard/src/runs`, `dashboard/src/signals` (f4e90de) |
| Failed evidence is never cached | 3cfbe19 |

How it works: [GUIDE_AUDIT](../../guides/GUIDE_AUDIT.md).

## Out of scope

- Fixing the signals it scores: 1b.
- Per-site results for a whole batch on the dashboard: 1d.
- A larger audit across more sites: later in Phase 1.

## Invariants the tests hold

- Every attribute in `detect.Attributes` has a definition, or the audit refuses to start.
- Every rule fix has a golden case in `golden.json`, and `verify` fails when one regresses.
- Health thresholds: `working` at 80% precision or more, `untested` under 10 scored items.

## Exit checklist

- [x] Definitions for every attribute
- [x] Two blind judges and the comparison
- [x] `verify` with golden cases
- [x] Scorecards with precision, recall and F1
- [x] Runs saved and shown on the dashboard
- [x] `make check` green, pushed to `main`
