# Drop a signal that repeats another, scores low, or QuickEnrich already holds

Status: Accepted

Date: 2026-11-01 to 2026-11-03, applied again 2026-11-09 and 2026-11-20.

## Context

* **Too many weak columns**: the first build carried every spec column plus ideas. On the first runs many were imprecise (`has_forum` 16%, `is_opensource` 13%, `has_interactive_demo` 7%), many repeated another column (`has_soc_2` is a `certs` value), some QuickEnrich already has (`hq_address`, `number_of_locations`), and the client gets `technologies` from another tool.
* **Tom reviewed the list**: on 2026-11-02 he marked a set "skip".

## Decision

* **Drop a column when** it repeats another column, is below a usable precision with no clear fix, Tom skips it, or QuickEnrich holds it from another source.
* **Fold, don't duplicate**: near-duplicates become values of one column (`is_d2c` and `is_marketplace` became `business_model` values; `is_mbe` and `is_wosb` became `ownership_certs`).
* **Keep the record**: every dropped column is listed with its reason in [GUIDE_SIGNALS](../guides/GUIDE_SIGNALS.md#dropped-signals) and the signal tracker, so it can be revived.

## Consequences

* The LLM call is shorter, and the audit scores fewer, better columns.
* Drops are reversible: `blog_last_post_date` and `hq_phone` came back with new rules; `does_philanthropy` came back and was dropped again ([0003](0003-awards-precise-from-toms-list.md)).

## Options considered

* **Ship every column and let buyers filter on confidence**: rejected; a wrong value costs more than a missing one (Tom).
* **Drop and record** (chosen).

## Evidence

* `f95b65f` "trim attribute set" (2026-11-03); `a02caa3`, `4f4c977`, `acbc150`, `e8173e4` (2026-11-03).
* `docs/decisions/dropped-signals.md` (removed in `6fb6117`, now the GUIDE_SIGNALS table): dates and precision per dropped column.
* `c35572a` drops `number_of_locations` (2026-11-10); `e50437b`, `2a17a4c` restorations (2026-11-06, 2026-11-09); `119a503` drops `does_philanthropy` (2026-11-20).
