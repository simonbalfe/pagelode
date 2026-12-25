# Phase 2: 30M-site cloud run

Done when: all ~30M sites in `all_company_crawl` are crawled and detected in the cloud, and the results are in QuickEnrich's warehouse.

**Why this phase second:** the 30M run is the goal of the spec ([the spec](../../reference/quickenrich-crawl-spec.md), section 1), but it is paid per site, so it runs only once Phase 1's signals score well. The plan and its reasoning: [cloud research](../../research/RESEARCH_CLOUD.md), [cost research](../../research/RESEARCH_COST.md).

## Sub-phases

| # | Sub-phase | Focus | Spec | Status |
|---|---|---|---|---|
| 2a | Cost cuts before scale | A 1,500-token budget on the LLM pass and the cheapest model that holds precision on the labelled sites ([LLM research](../../research/RESEARCH_LLM.md#recommended-order)) | Placeholder | Not started |
| 2b1 | Shard runner and 1M crawl benchmark on the crawler box | A restart-safe `shards` runner that splits a list into 10k shards in R2, crawls each, uploads it and writes a done marker; a crawl-only 1M benchmark on the crawler box for sites per second, hours per 1M and the live, dead, parked and blocked mix | [SPEC_PHASE_2B1_SHARD_RUNNER](SPEC_PHASE_2B1_SHARD_RUNNER.md) | In progress |
| 2b2 | Cloud setup | Project, bucket and Batch Spot job, each task one `shards run --shard N`; CPU, RAM and GB per shard; RDAP and Wayback rate limits measured | Placeholder | Blocked on Simon |
| 2c | 1M-site pilot | 100 shards, BigQuery external tables, live, dead, parked and blocked rates measured | Placeholder | Not started |
| 2d | Scale to 30M | Recrawl of blocked, errored and render-skipped sites, then runs of ~1M until all 30M are done | Placeholder | Not started |

## Why this order

1. **2a first.** The cost model's largest lever is the LLM pass (detection already runs in parallel); one benchmark after it gives the real cost per site.
2. **2b1 after 2a.** The benchmark sets parallelism, so it measures the code that will run at scale. It runs on the crawler box we already pay for, so it needs no billing project.
3. **2b2 after 2b1.** The cloud job runs the same runner one shard per task, sized from 2b1's numbers. It needs the billing project and Simon's approval to create resources.
4. **2c after 2b2.** The pilot settles the model cost and the blocked rate, the two numbers one shard cannot.
5. **2d last.** Each ~1M run reuses the pilot's settings; the recrawl comes first so blocked sites are retried before the next shard.

## Later in Phase 2, not split yet

- A fleet-wide host limit through Memorystore Redis, only if hot hosting IPs show up.
- A raw HTML retention policy (spec section 7, undecided).

## Splits

- 2b became 2b1 and 2b2: the runner and a 1M crawl benchmark can run now on the crawler box, while the cloud setup waits on billing. 2b2 reuses the 2b1 runner unchanged, one shard per Batch task.
