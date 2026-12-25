# A faster, cheaper accuracy audit

Why: the audit ([GUIDE_AUDIT](../guides/GUIDE_AUDIT.md), [ADR 0012](../decisions/0012-audit-with-two-judges-and-golden-cases.md)) sends every live site to two heavy judges, one `claude -p` call per site per route. On the new 10k batch (about 7,000 live sites) that is about 56,000 calls and 6 hours of Simon's Claude limit. This page measures, from saved runs only, what a smaller audit would lose. Estimates are marked [INFERENCE]; prices are list prices per million tokens (input / output) on 2026-11-29.

## Bottom line

1. **A smaller judge scores the same.** Sonnet alone puts every signal within 3 points of the opus plus sonnet scorecard, and gives the same verdict as opus on 99% of fired values. Haiku and DeepSeek are untested (test 1 below).
2. **Vendor matters more than size.** Opus and Codex (two heavy models from different vendors) disagree about 5 times more often than opus and sonnet. A second judge is worth having only if it comes from another vendor.
3. **Judge a sample, not every site.** Precision within 5 points on every signal needs about 1,050 page-route sites, 270 code, 80 DNS and 80 state, out of 7,000. Recall is what needs many random sites.
4. **Recommended:** 1,000 random sites plus the fired values each signal still needs, two cheap judges from different vendors, opus only on the items they disagree on. About 9,000 calls and 1 hour instead of 56,000 calls and 6 hours; about $40 per 10k batch on the Batch API, or no spend on the subscriptions.
5. **The risk:** a ±5 point margin instead of ±1 to 3 on common signals, wider recall intervals on mid-frequency signals, and errors shared by both cheap judges pass unseen. A 5% opus spot check of agreed items measures that.

## Today, measured

| Measure | Value | Source |
|---|---|---|
| Calls for 2,000 sites, every signal, two judges | 16,270 (12,176 main run, 4,094 LLM signals) | `model-ladder`, `model-ladder-ai` `judgments.jsonl` |
| Wall time | 78 min + 19 min = 97 min | First and last `at` per run |
| Throughput | 154 calls a minute at `--concurrency 8` (8 sites, up to 48 calls in flight) | Same |
| Time per site | About 18 s, set by the page call | 78 min × 8 workers / 2,081 sites |
| Prompt per call | page 45k chars, code 21k, DNS 3k, state 3k, LLM signals 40k | `prompts/` per route |
| Answer per call | page 2.8k chars, code 0.9k, DNS 0.8k, LLM signals 1.3k | `judgments.jsonl` |
| Tokens per site per judge | about 36k in, 2k out | chars / 3 for the newer Claude tokenizer [INFERENCE] |

- **Latency follows the number of questions, not the prompt size.** The LLM-signal call (40k chars, 6 questions) finished about 4.5 s per site; the page call (45k chars, about 40 questions) ends 8 to 9 s after the DNS call of the same site.
- **Sonnet is barely faster than opus here:** its page call ends 7.6 s after DNS, against 9.4 s for opus.
- **Per 7,000 live sites:** 56,000 calls, about 6 hours on the subscription. Priced on the API it would be about $1.3k with opus at list price, $650 with the Batch API, plus about $40 for DeepSeek.

## 1. Do smaller judges score as well?

Method: each run was copied to a scratch folder, judge B's answers were replaced by judge A's under B's name, and `quickenrich-audit score` rebuilt the scorecard as if A had judged alone; then the same for B. No model calls.

| Pair (run, sites) | Agree when either says yes: page / code / DNS | Same verdict on a fired value | Single-judge precision gap, signals with 30+ fired |
|---|---|---|---|
| Opus and sonnet (`model-ladder`, 2,000 random) | 94% / 97% / 99.5% | 99.1% of 22,303 | Median 0.4 points, 36 of 38 within 5, max 10.6 |
| Opus and sonnet, LLM signals (`model-ladder-ai`, 2,047) | 86% (lists, partial matches count as disagreement) | 97.7% of 7,644 | Median 0.3, max 2.4 |
| Opus and Codex (`batch10k-weak-20261116`, 872 flagged) | 71% / 96% / n/a | 95.6% of 820 | Median 2.9, 11 of 14 within 5, max 11.9 |
| Opus and Codex (`batch10k-fixed-20261117`, 853 flagged) | 77% / 88% / n/a | 94.5% of 636 | Median 2.7, 10 of 12 within 5, max 6.7 |

- **Sonnet alone against the two-judge key:** median 0.5 points, max 2.7, no signal over 5. Opus alone: one signal over 5 (`customer_names`, 36% against 46%).
- **The batch10k runs are harder sites** (flagged, mostly weak signals), so part of the opus and Codex gap is the sample, not the model.
- **DNS and code routes barely need a judge:** opus and sonnet disagree on 0.5% of DNS items and 1.2% of code items; DNS precision is 97 to 100% on every signal.

### Where they disagree

| Kind | Opus and sonnet | Opus and Codex |
|---|---|---|
| One judge says unknown, or says yes without a verified quote | 1,012 items (73%) | Codex gives most of the unknowns (102 against 16 for opus) |
| Both answered, but differently | 369 items, 305 on the page route, mostly booleans: `has_knowledge_base`, `has_login`, `has_academy`, `has_blog`, `has_esg` | Codex says yes where opus says no on `has_esg`, `has_case_studies`, `has_reviews`, `has_newsletter` |
| Different values | Phones with and without a trunk zero (`+3907093529200` against `+397093529200`), `other` against a named gateway, `company_type` and `business_model` labels | Few; these runs had few value signals |
| Signals with a precision gap over 3 points | `customer_names` 11, `has_knowledge_base` 6, `certs` 4, `has_mobile_app` 4, `highest_price_amount` 4 | `has_esg` 12, `has_case_studies` 9, `has_chat` 7, `has_mobile_app` 6 |

- Disagreements gather on fuzzy page questions where the definition leaves room ("is this a knowledge base"), not on facts. Sharper definitions would close more of the gap than a bigger model.
- 36% of opus and sonnet page calls have at least one disputed item, but only 1.8% of page items are disputed. Re-asking only the disputed questions is the cheap way to escalate.

## 2. How many judged items each signal needs

Precision within ±E points at 95% needs n = 1.96² p (1 − p) / E² fired values, fewer when the signal fires less often than that. p is the signal's precision in `model-ladder`; fired counts are scaled from 2,000 random sites to 7,000. A judged site answers every question on its route, so sites are shared across signals.

| Signal | Fired on 7,000 | Precision | Judged for ±5 |
|---|---|---|---|
| `support_channels` | about 6,000 | 96% | 73 |
| `hq_phone` | about 4,800 | 85% | 185 |
| `has_blog` | about 2,800 | 79% | 231 |
| `certs` | about 500 | 62% | 211 |
| `awards` | about 150 | 32% | 103 (most of them) |
| `has_mcp` | about 20 | 100% | all of them |
| `company_type` (LLM) | about 6,750 | 51% | 364 |

| Route | Sites for ±5 on every signal | With 1,000 random sites first | Judged today |
|---|---|---|---|
| page | 1,049 | 1,728 | 7,000 |
| code | 265 | 1,140 | 7,000 |
| dns | 83 | 1,000 | 7,000 |
| state | 77 | 100 (any status) | 100 |
| LLM signals (page) | 424 | 1,068, inside the page set | 7,000 |

- **±10 points** halves the page set to 415 sites.
- **Recall needs random sites.** Signals with recall within ±5: 11 of 56 with 500 random sites, 16 with 1,000, 39 when all 7,000 are judged. Health is set from precision ([GUIDE_AUDIT](../guides/GUIDE_AUDIT.md#health-thresholds)), so recall can live with wider intervals.
- **Rare signals cost nothing to cover:** they fire on a few dozen sites, so the sample judges all of them, as today.
- **Re-runs are already free:** after one judged pass, `check` scores a new detector against `gold.jsonl` with no calls. Only a new batch of sites needs judging.

## 3. Cheaper designs

| Design | Saving | Accuracy risk | Verdict |
|---|---|---|---|
| Judge a stratified sample: random sites plus fired values per signal | About 5 to 8 times fewer calls | ±5 points per signal; recall intervals wider | Do it |
| Cheap judges from two vendors, opus only on disagreements (cascade, [Trust or Escalate](https://arxiv.org/abs/2407.18370), [PoLL](https://arxiv.org/abs/2404.18796)) | Opus sees about 2% of items | Shared mistakes of the two cheap judges pass through | Do it, with a 5% opus spot check of agreed items |
| LLM signals in the same run as the rest | The page bundle is sent once, not twice: about 35% fewer input tokens and 2 fewer calls per site | None; the calls are already grouped by route | Do it |
| One call per site for all routes | 3 calls become 1 | Latency grows with question count, so one call is slower per site; 60 questions on one 25k-token prompt may lose accuracy | Skip until test 4 |
| Skip the judge where code proves the value (`matched_in_source`, quotes) | Small | High: `matched_in_source` proves the trigger exists, not that the value is right. 21 of 78 rules with 30+ triggers are under 80% precise even with a located trigger (for example `phone.tel_link` 88%, `last_update.sitemap_lastmod` 86%) | Only for rules at 98% or more over 200+ items (13 rules, mostly DNS); give them a small monitor sample |
| Verify claims from a short snippet (show the value and its proof window, not the whole page) | About 20 times fewer input tokens per fired value | The judge sees the answer, so it leans to yes; breaks the blind rule of [ADR 0012](../decisions/0012-audit-with-two-judges-and-golden-cases.md) | Only after test 3 measures the lean with planted false claims |
| Anthropic Batch API | 50% off; stacks with cache hits; most batches finish within 1 hour, 24 h at most, 100,000 requests per batch | None | Use it if Simon approves API spend ([ADR 0013](../decisions/0013-llm-through-subscriptions.md) keeps judges on subscriptions today) |
| Prediction-powered inference ([PPI](https://arxiv.org/abs/2301.09633)) | Corrects judge bias with 100 to 200 hand labels and gives valid intervals | Needs hand labels (issue #1) | Later, once hand labels exist |
| One DNS answer per unique mail or name server domain | 1,988 DNS sites had 516 distinct MX domains and 548 NS domains | None | Not needed once DNS is sampled |

### Prices for a judge

| Model | List | Batch |
|---|---|---|
| Claude Opus 5.5 | $4 / $20 | $2 / $10 |
| Claude Sonnet 5.5 | $2 / $10 | $1 / $5 |
| Claude Haiku 5.5 (prompts up to 100k tokens) | $0.10 / $0.50 | $0.05 / $0.25 |
| DeepSeek V4 Flash | $0.14 / $0.28 | n/a ([RESEARCH_LLM](RESEARCH_LLM.md)) |

## Recommended design

1. **Free layer on every site, every run:** `verify` (golden cases, `matched_in_source` and the other checks), then `check` against existing gold. No change.
2. **Sample:** 1,000 random live sites judged on every signal, plus fired values topped up per signal until its ±5 sample is reached, picking sites that already carry other fired signals, plus 100 state sites. The LLM signals ride in the same page call.
3. **Two cheap judges from different vendors:** Haiku 5.5 (or Sonnet if test 1 fails) and DeepSeek V4 Flash through pi.
4. **Escalate:** each disputed item goes to opus with only the disputed questions; two of three answers become the key.
5. **Spot check:** opus judges 5% of agreed items, to measure how often both cheap judges are wrong together.

Code changes this needs: `plan.go` picks flagged sites that overlap and asks every fired signal on their route, `--flagged` takes a per-signal size from the last run's precision, and `compare.go` adds a third answer as tie-break.

## Speed and cost per 10k sites (about 7,000 live)

| Design | Calls | Time | Cost |
|---|---|---|---|
| Today: opus and DeepSeek, every site | about 56,000 | about 6 h on the subscription | $0 billed, 6 h of Simon's limit; $1.3k at opus list price |
| Recommended, subscriptions | about 9,000 (4,000 per judge, about 940 escalations) | about 1 h at today's throughput | $0 billed |
| Recommended, Batch API | Same | Most batches under 1 h | about $40: Haiku $3, DeepSeek $6, opus escalations $30 [INFERENCE] |
| Every site with cheap judges and escalation, Batch API | about 45,000 | Most batches under 1 h | about $160, recall on as many signals as today [INFERENCE] |

- Tokens per judge in the recommended design: about 38M in and 3M out, against 255M in and 14M out per judge today [INFERENCE].
- The escalation share assumes 45% of page calls have a disputed item, between the 36% of opus and sonnet and the 44% of the LLM-signal run. Two cheap judges may disagree more; test 2 measures it.

## Accuracy risk

- **No human labels anywhere:** every number here is one model against another. Opus and sonnet share a vendor, so their 99% agreement may hide shared errors.
- **Haiku and DeepSeek have no saved runs** on these sites, although DeepSeek is today's default second judge.
- **The ±5 margin is per signal.** Today's full run gives ±1 to 3 on common signals; the sample gives ±5 everywhere, which still separates the 60% and 80% health bands except within 5 points of a band edge.
- **Recall loses most:** 16 of 56 signals within ±5, against 39 when every site is judged.
- **Disputes are dropped today and stay dropped.** Escalation turns most of them into scored items, which reduces the easy-site bias of issue #4.

## Tests that would settle the rest

None were run: Simon's Claude limit is in use by another worker. Each test replays saved evidence, so no site is fetched again: copy the run, set `models` in its `plan.json` to opus plus the new judge, keep the opus judgments, and run `quickenrich-audit run --out COPY --keep` without R2 secrets so nothing is uploaded or deleted. The run then calls only the new judge.

| Test | Settles | Cost | Time |
|---|---|---|---|
| 1. Haiku 5.5 on `model-ladder` and `model-ladder-ai` (8,135 calls) | Whether a small judge matches opus per signal | Subscription limit, or about $5 on the Batch API | About 1 h on the subscription, under 1 h batched |
| 2. DeepSeek V4 Flash on the same runs, through pi | Cross-vendor cheap pair; real escalation share | About $10 at list price | About 1 h |
| 3. Snippet verification: 500 fired values with a known key plus 100 planted false claims, Haiku | Whether a non-blind short prompt leans to yes | Under $1 | Minutes |
| 4. One call per site on 200 `model-ladder` sites, Haiku | Whether merging routes keeps agreement | Under $1 | Minutes |

## Sources

- Saved runs: `data/audits/model-ladder`, `model-ladder-ai`, `batch10k-weak-20261116`, `batch10k-fixed-20261117`
- [Claude pricing](https://platform.claude.com/docs/en/about-claude/pricing), [Claude batch processing](https://platform.claude.com/docs/en/build-with-claude/batch-processing)
- [Replacing Judges with Juries (PoLL)](https://arxiv.org/abs/2404.18796): a panel of small models from different vendors beat one large judge at over 7 times less cost
- [Trust or Escalate](https://arxiv.org/abs/2407.18370): cheap judges first, a stronger one only when unsure, with a guaranteed agreement level; up to 87% lower cost
- [Prediction-powered inference](https://arxiv.org/abs/2301.09633), [PPI for LLM-judged evaluation](https://arxiv.org/abs/2606.05308): a small hand-labelled set corrects a large judged set
- [FrugalGPT](https://arxiv.org/abs/2305.05176): model cascades
