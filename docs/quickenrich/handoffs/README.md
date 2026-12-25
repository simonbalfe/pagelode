# Handoffs

End-of-session state, so the next session (fresh context, maybe another model) picks up without the conversation. Each is derived from the repo, not from memory. **Read the newest before resuming.**

- Write one only when work is left mid-flight: `HANDOFF_PHASE_<PHASE>_<SLUG>.md`, for example `HANDOFF_PHASE_1B_WEAK_SIGNALS.md`. The `handoff` skill writes it.
- Add it to the top of the table below. When the work ships, set its row to `Closed (<short sha>)`; never delete a handoff.

| Handoff | Sub-phase | Written | Status |
|---|---|---|---|
| [HANDOFF_PHASE_2B1_1M_SCRAPE_AND_DETECT](HANDOFF_PHASE_2B1_1M_SCRAPE_AND_DETECT.md) | 2b1 1M scrape & offline rule detection | 2026-12-16 | Open |
| [HANDOFF_PHASE_2A_COST_CUTS](HANDOFF_PHASE_2A_COST_CUTS.md) | 2a Cost cuts before scale | 2026-11-28 | Closed (60ce409) |
