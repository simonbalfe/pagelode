# Handoff: 2a cost cuts before scale

## Where it stands

- Main checkout, branch `main`, last commit `c061c66` (pushed). All of the work below is **uncommitted** in the working tree; nothing is pushed or deployed.
- `make check` passed on this tree (the docs link check passes when run from a shell with `bun` on PATH).
- `.claude/settings.json` was already modified before this work; it is not part of it.

## Done

- **Model test** on 2,081 judged live sites from the 16 Nov 10k batch: results in [RESEARCH_LLM](../research/RESEARCH_LLM.md#model-test-2081-judged-sites). Leader: Hunyuan 4 Flash (`tencent/hy4-flash`) with thinking off.
- **Thinking off:** `PAGELODE_LLM_NO_THINKING` (`internal/config/config.go`, `internal/llm/openrouter.go` `reasoningFor`).
- **Cheapest provider first:** `PAGELODE_LLM_PROVIDER_SORT`, default `price` (`providerSort`).
- **Lean input** (`internal/llm/trim.go`): lines repeated across a site's pages and cookie banners dropped; an over-budget page keeps its first block and its most relevant blocks.
- **One call:** integrations asked inside classification when classification runs (`classify.go` `splitOutput`, `bundlePages` `withIntegrations`); `extract.go` runs alone only when nothing is left to classify.
- **Caching:** classification instructions are the same for every site (`classificationSystem`, a `Requested:` line in the user message) and sent with a `cache_control` marker.
- **Compact rule hints:** `json.Marshal` instead of `MarshalIndent` (`bundle.go`).
- **Docs:** `GUIDE_PIPELINE.md` (LLM step), `GUIDE_REPO_COMMANDS.md` and `.env.example` (two new settings), `RESEARCH_LLM.md` (model test, how Keenable, Parallel, Exa and Jina cut tokens, applied results).

## Left

1. Commit and push the working tree as one change once Simon approves the deploy (`git add` the files in `git status`, trailer `Work: 2a-cost-cuts`).
2. Win back the small score drop (69 to 67 overall; business model 85 to 80, job titles 45 to 40, AI native 64 to 57). Start in `internal/llm/classify.go`: the fixed instructions now carry every definition, even unrequested ones. Then check `relevantText` in `internal/llm/trim.go`.
3. Set the 2a row in `SPEC_MASTER_CHECKLIST.md` (orchestrator) and write the 2a spec under `docs/phases/phase-2/` if this becomes the sub-phase's work.
4. Optional: a few more cheap models with thinking off, scored the same way (DeepSeek V4 Flash was the next candidate).

## Decisions made

- Thinking off is a setting, default off, because models that cannot think reject the `reasoning` field.
- Provider sort defaults to `price`; it made the Hunyuan run slower (about 25 minutes against 15 for 2,081 sites).
- The industry and company-type lists stay in the instructions: the JSON schema is not billed and the model never reads it, so removing them from the prompt would lose the taxonomy.
- No ADR written; the choices are recorded in the guide and the research doc.

## Watch out for

- Tencent caches only with the `cache_control` marker; without it 0 tokens are cached.
- Qwen 3.7 Flash fails every call: its provider has no strict JSON schema, which we require (`require_parameters`).
- Ling 3.1 Flash and Ling 3.0 Tiny were dropped: one provider refusing calls (429), and too slow.
- Test data is local and gitignored: `data/runs/model-ladder/` (one `detect-<model>` folder per run, `check-*.txt` scores), and `data/audits/model-ladder` and `data/audits/model-ladder-ai` (the judge answers, kept with `--keep` and also saved to R2 and Postgres).
- The first judge pass skipped the six AI-only signals because its base labels had no AI answers; `model-ladder-ai` judged them separately. Score a run against both audits.

## Waiting on

- Simon: approval to commit and push, which deploys to the VPS and the crawler box.

## First command next session

```
git status --short && bin/quickenrich-audit check --run data/audits/model-ladder-ai --detect data/runs/model-ladder/detect-tencent_hy4-flash-lean-cache
```
