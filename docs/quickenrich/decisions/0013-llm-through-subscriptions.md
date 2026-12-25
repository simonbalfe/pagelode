# LLM calls run through Simon's subscriptions; no OpenRouter spend

Status: Accepted

Date: 2026-11-11, extended 2026-11-20.

## Context

* **Pay-per-token cost**: every LLM call went to OpenRouter. The 2026-11-10 deep audit cost $72.45 (issue #3), and each detection run with `--llm` cost money on top.
* **Subscriptions were already paid for**: Simon's Claude subscription runs `claude -p` at no extra cost.
* **Codex was cancelled**: the second judge needed another vendor.

## Decision

* **Model names pick the route**: `claude-code/<model>` runs through the local `claude` CLI, `pi/<provider>/<model>` through the local `pi` CLI; anything else goes to OpenRouter.
* **No OpenRouter spend** locally or on a server unless Simon asks.
* **Defaults**: `claude-code/opus` is the first judge, `pi/deepseek/<model>` the second, and `PAGELODE_LLM_MODEL` is a `claude-code/<model>`.

## Consequences

* Audit and LLM runs cost nothing per call, but run where the CLIs are logged in.
* The OpenRouter client stays in the code, with per-site cost recorded as `llm_cost_usd`, for when Simon approves a paid run.

## Options considered

* **OpenRouter for everything**: rejected; paid per token.
* **Gemini batch mode**: dropped on 2026-10-31 for one provider.
* **Subscription CLIs** (chosen).

## Evidence

* `5ce07a0` "drop Gemini provider and batch mode, keep OpenRouter only" (2026-10-31).
* `b1361f9` "run judges through local claude and codex CLIs" (2026-11-11).
* `38d3ff8` "pi provider replaces codex; no OpenRouter spend" (2026-11-20).
* Issue #3.
