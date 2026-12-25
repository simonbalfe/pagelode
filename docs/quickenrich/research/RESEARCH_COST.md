# Cost and time

For the 30M-site crawl on [RESEARCH_CLOUD](RESEARCH_CLOUD.md). List prices as of 2026-10-31. [INFERENCE] = guess until the one-shard benchmark.

## Inputs

| Input | Value | Source |
|---|---|---|
| Sites, pages | 30M (18 to 21M live), 80 to 95M pages | Spec 1 |
| Stored data | ~5 TB (3 to 4 TB HTML + Parquet) | Spec 1; Parquet [INFERENCE] |
| Sites/s per VM | 1 to 6.9 | 6.9 = [fast settings](../guides/GUIDE_REPO_COMMANDS.md#fast-settings), no renders |
| VM | Spot `n2d-standard-8` ~$0.16/h, ~$0.20/h with disk | [Vantage](https://instances.vantage.sh/gcp/n2d-standard-8) |
| Cloud Storage | ~$0.02/GB-month; $0.005/1,000 writes | [GCS](https://cloud.google.com/storage/pricing) |
| LLM | `gpt-4.1-mini` $0.40/$1.60 per M; ~3,000 in, ~300 out [INFERENCE] per live site | [computeprices](https://computeprices.com/providers/openrouter/models/gpt-4-1-mini); `PAGELODE_LLM_MAX_INPUT_TOKENS` |

## Baseline cost

| Item | Estimate |
|---|---|
| Compute | 6.9/s: 1.2k VM-h ≈ $240; 3/s: 2.8k h ≈ $560; 1/s: 8.3k h ≈ $1,700 |
| Storage writes (~135M objects) | ≈ $700 once |
| Storage 5 TB | ≈ $100/month |
| BigQuery | < $50 |
| LLM, 20M sites | 60B in + 6B out ≈ $34k (93% of bill) |
| Proxies, CapSolver | Not estimated; depends on blocked rate (target < 10%) |

## Time

VM-hours fixed; more VMs finish sooner. Ceiling is shared-host blocks.

| VMs × sites/s | 30M sites |
|---|---|
| 4 × 3 | 29 days (spec target) |
| 10 × 3 | 12 days |
| 24 × 1 | 14 days |
| 20 × 6.9 | 2.5 days, more blocks |

Phases [INFERENCE]: setup 1 to 2 days; benchmark < 1 day; 1M pilot 1 to 3 days; remaining 29M 1 to 4 weeks; recrawl a few days.

## Findings in the code

- `pending` (`internal/llm/classify.go`): nearly every live site gets an LLM call; spec 5.10 says skip when rules settle.
- `writeSection` (`internal/crawl/markdown.go`) + `bundlePages` (`internal/llm/bundle.go`): header and footer on every page; same nav up to 9 times in the 12,000-char budget.
- `detectAll` (`internal/pipeline/detect_sites.go`): `PAGELODE_DETECT_CONCURRENCY` sites at once; each site still makes up to 3 sequential calls of ~2 s.
- Commit `5ce07a0` removed Batch mode and the Gemini provider; restorable.
- `classifySystem`: system prompt < 1,024 tokens and varies, so no prompt caching.

## LLM savings (20M sites)

| Lever | Cost | Risk |
|---|---|---|
| `gemini-2.5-flash-lite` or `gpt-4.1-nano`, $0.10/$0.40 ([computeprices](https://computeprices.com/providers/openrouter/models/gemini-2-5-flash-lite)), via `PAGELODE_LLM_MODEL` | $34k → $8.4k | Check on 200 hand-labelled sites (spec 1.1) |
| Batch API 50% off (OpenAI, [Gemini](https://developers.googleblog.com/en/scale-your-ai-workloads-batch-mode-gemini-api)), restore `5ce07a0` | $8.4k → $4.2k | 24 h latency |
| Header/footer only on Home, 1,500-token budget | Input halved | Low |
| One quote, not 1 to 3 | Output ~halved | Spec 2.4 needs evidence for true values only |
| `gpt-oss-20b` $0.018/$0.09 | ≈ $4.3k measured | 8% bad JSON, 33% quotes not verbatim (50 sites) |
| Distilled classifier (~100k labels ≈ $150) | Further 70 to 80% | Upkeep; only for repeated 90-day recrawls |
| Self-host L4 Spot `g2-standard-8` ~$0.37/h ([Spare Cores](https://sparecores.com/server/gcp/g2-standard-8)) | ≈ $1k [INFERENCE] | Skip; little gain over `gpt-oss-20b` |

Recommended: `flash-lite` + Batch + stripped nav + 1,500 tokens + one quote: 30B in × $0.05/M ≈ $1.5k, 3B out × $0.20/M ≈ $0.6k, total ≈ $2.1k.

## Compute savings

| Lever | Status |
|---|---|
| Plain HTTP first (`PAGELODE_RENDER=never`, then `--recrawl render_skipped`); renders cost 10 to 20× | Built |
| Lightpanda before Patchright for every render ([browser order](../guides/GUIDE_PIPELINE.md#browser-order)) | On (`PAGELODE_LIGHTPANDA_TIMEOUT_MS`, `0` disables) |
| `PAGELODE_BROWSER_BLOCK_ASSETS=true` | Env var |
| `PAGELODE_PRICING_RENDER=auto` | Env var |
| Fast settings (`PAGELODE_SITE_CONCURRENCY=400`, …) | 145 s per 1,000 sites |
| `t2d`, `e2`, Arm `t2a`/`c4a`: 30 to 50% [INFERENCE] | Benchmark; Arm needs multi-arch images |

Compute: $250 to $1,700 → ~$200 to $600 [INFERENCE].

## Storage savings

- One HTML archive per shard instead of ~45k objects: ~135M writes → ~3k, saves ≈ $700.
- Archive class after 30 days ($0.0012/GB): ~$6/month vs ~$100.
- `PAGELODE_LINKS=relevant` cuts 4B link rows but breaks spec 2.2; only if Tom agrees.

## Totals

| | Baseline | Optimized |
|---|---|---|
| LLM | $34k | ≈ $2.1k |
| Compute | $250 to $1,700 | ≈ $200 to $600 |
| Storage | ≈ $700 + $100/month | ≈ $10 + $6/month |
| Total | ≈ $35k to $36k | ≈ $2.5k to $3k |

## Order of work

1. Strip repeated nav; 1,500-token budget.
2. Test `flash-lite`, `gpt-4.1-nano`, `gpt-oss-20b` vs `gpt-4.1-mini` on the 200 labelled sites; keep the cheapest that holds precision.
3. Restore Batch from `5ce07a0` if per-call price or rate limits need it; `detectAll` already runs in parallel.
4. Compute settings; benchmark one shard.
5. Pack HTML per shard; lifecycle rule.

## Main uncertainties

1. Render share: 10 to 20× spread in sites/s.
2. Model: 4× cost spread.
3. Blocked rate: proxy and CapSolver spend.
4. Shared-host speed ceiling.

Benchmark settles 1 and 4; pilot settles 2 and 3.

## Providers and hosting

Which model to pick and how to call the LLM less: [RESEARCH_LLM](RESEARCH_LLM.md).

20M calls ≈ 60B in, 8B out, no reasoning tokens. Prices per M tokens.

| Option | Price | 20M calls | Notes |
|---|---|---|---|
| Gemma 4 26B, OpenRouter | $0.068 / $0.225 | ~$5.9k | Wired in (`PAGELODE_LLM_MODEL`) |
| Gemma 4 26B, [DeepInfra](https://deepinfra.com/pricing) | $0.07 / $0.34 | ~$6.9k | OpenAI-compatible |
| Claude Haiku 5.5 Batch ([Anthropic](https://platform.claude.com/docs/en/models/haiku-5-5/overview)) | $0.05 / $0.25 (list $0.10 / $0.50) | ~$5k | ~30% more tokens than Haiku 4.5; adaptive thinking default; needs batch client |
| DeepSeek V4.1 Flash, off-peak | $0.15 / $0.60, cached $0.003 | ~$11k | Peak 2× |
| Gemini 3.1 Flash-Lite Batch ([Google](https://ai.google.dev/gemini-api/docs/pricing)) | $0.125 / $0.75 | ~$13.5k | Batch code removed in `5ce07a0` |
| Self-host Gemma 4 26B-A4B, H100 (Vast.ai ~$2.14/h, RunPod $1.99 to $2.69/h) | GPU-hour | ~$1.3k to $3.9k [INFERENCE] | 4B active; 600 to 1,800 GPU-h; free vLLM prefix caching |
| Modal H100 ~$3.95/h ([computeprices](https://computeprices.com/providers/modal/gpus/h100)) | GPU-hour | ~$2.4k to $7.1k [INFERENCE] | Suits bursty, not steady batch |
| On-prem RTX 5090 (~$2.5k) | Electricity | 2 to 4 months, one card [INFERENCE] | Only for year-round load |

Self-host throughput unmeasured; benchmark 1 hour on one H100 with 1,000 real bundles.

## Ways to cut cost, largest first

| Lever | Saving |
|---|---|
| Reasoning off or low (measure accuracy) | ~60% of a reasoning call |
| Skip when rules settle it or site outside ICP (gate before `internal/llm`) | Whole calls |
| Section filter in `internal/llm/bundle.go`: drop nav, footers, repeats; keep keyword blocks; cap 800 to 1,000 tokens | 10 to 20% |
| Distilled CPU classifier on 20k to 50k LLM labels; LLM only for unsure (no quotes) | Most of the rest |
| Prompt caching | Small; free when self-hosting |
