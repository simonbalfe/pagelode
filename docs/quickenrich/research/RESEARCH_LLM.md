# Which LLM, and how to call it less

Why: the LLM step is the largest cost of the 30M-site run ([cost research](RESEARCH_COST.md)), and Tom judges accuracy first, so the cheapest setup is the one that keeps precision while making the fewest calls. How the LLM step works today: [GUIDE_PIPELINE](../guides/GUIDE_PIPELINE.md#llm-step). Estimates are marked [INFERENCE]; prices are list prices per million tokens (input / output) and change often, so check the provider page before spending.

## Bottom line

1. **Call the LLM less before buying a cheaper one.** Input tokens drive the bill, and most of our input is page markdown the model does not need.
2. **Test three cheap models on the 443 saved sites:** Claude Haiku 5.5 (free on Simon's subscription for the test), Gemini 2.5 Flash-Lite and Gemma 4 26B. Keep the cheapest that holds precision; run it through a batch API at half price.
3. **Self-host only if the pilot bill is still large.** At our volume a GPU beats per-token prices on paper, but only after a one-hour benchmark proves the throughput, and it adds a service to run.

## The volume

| Measure | Value | Source |
|---|---|---|
| Live sites that reach the LLM | about 20M of 30M | [cost research](RESEARCH_COST.md#llm-savings-20m-sites) |
| Tokens per live site today | about 3,000 in, 300 to 400 out, up to 3 calls | [cost research](RESEARCH_COST.md#inputs) |
| Whole run | about 60B in, 8B out | [cost research](RESEARCH_COST.md#providers-and-hosting) |
| Per day over a month | about 2B tokens | 60B / 30 [INFERENCE] |

## Hosted models for the whole run

| Model | Price (batch where offered) | Whole run | Notes |
|---|---|---|---|
| Gemini 2.5 Flash-Lite, batch | $0.05 / $0.20 | about $4.6k | Cheapest of the big three; older model; Gemini batch code was removed in `5ce07a0` |
| Claude Haiku 5.5, batch | $0.05 / $0.25 | about $5.0k | The same model as the local `claude-code/haiku`, which we can test free; needs a batch client |
| Gemma 4 26B, OpenRouter | $0.068 / $0.225 | about $5.9k | Already wired in (`PAGELODE_LLM_MODEL`); OpenRouter now has a half-price batch API |
| Gemma 4 26B, DeepInfra | $0.07 / $0.34 | about $6.9k | DeepInfra is usually the cheapest host for open models |
| DeepSeek V4 Flash | $0.14 / $0.28, cache hit $0.003 | about $10.6k, less with cache hits | Our second judge's family; cheap only if the fixed prompt is cached |
| Gemini 3.1 Flash-Lite, batch | $0.125 / $0.75 | about $13.5k | Newer, pricier |
| GPT-5.4 nano | $0.20 / $1.25 | about $22k | Too expensive for this job |
| `gpt-oss-20b` | $0.018 / $0.09 | about $4.3k measured | Rejected: 8% bad JSON, 33% quotes not verbatim on 50 sites |

- **Same model, different host:** one open model can cost 10 times more on one host than another, so price the host, not the model.
- **Batch stacks with caching** on Anthropic and OpenAI; on Gemini it depends on the model, and an expired Gemini batch job can return nothing.

## Self-hosting

| Option | Cost | Notes |
|---|---|---|
| Gemma 4 26B-A4B on a rented H100 (Vast.ai about $2.14/h, RunPod $1.99 to $2.69/h) | about $1.3k to $3.9k for the run [INFERENCE] | 4B active parameters; 600 to 1,800 GPU hours; vLLM prefix caching is free |
| Modal H100, about $3.95/h | about $2.4k to $7.1k [INFERENCE] | Suits bursts, not a steady batch |
| Own RTX 5090, about $2.5k | Electricity | 2 to 4 months on one card [INFERENCE]; only worth it for year-round load |

- **Break-even:** guides put the crossover near 2M tokens a day; we would run about 1,000 times that, so volume is not the blocker.
- **The real costs:** idle GPUs, the time to run and watch a model server, and spot interruptions. Blog analyses that say "APIs win" count these.
- **Bad JSON goes away:** vLLM can force output to match our JSON schema (guided decoding), which fixes `gpt-oss-20b`'s 8% bad JSON; made-up quotes stay, and our verbatim check already drops them.
- **Throughput is unmeasured.** Benchmark one hour on one H100 with 1,000 real bundles before committing ([cost research](RESEARCH_COST.md#providers-and-hosting)).

## Calling the LLM less, largest saving first

| Lever | What it changes in our pipeline | Saving |
|---|---|---|
| A classifier settles the clear negatives | Train a small CPU classifier (text embeddings plus logistic regression) per attribute on 20k to 50k LLM-labelled sites; when it is sure the answer is no, write `false` and do not ask. A `false` needs no evidence ([ADR 0009](../decisions/0009-rule-tagged-evidence.md)), so the evidence rule holds; positives still go to the LLM for a quoted proof | Most calls for rare signals such as `is_mainly_crypto` and `is_ai_native` [INFERENCE] |
| Snippets instead of pages | Classification sends the markdown of up to 11 pages. The snippet decisions step already sends only short candidate lines (`internal/llm/decide.go`); do the same for classification | Input from about 3,000 to under 1,000 tokens [INFERENCE] |
| Strip repeated navigation | Header and footer repeat on every page in the bundle (`internal/llm/bundle.go`); measured on 300 judged sites, 30% of the page text is lines repeated on another page of the same site | About 30% of page text |
| Send each page once | Classification (`internal/llm/classify.go`) and extraction (`internal/llm/extract.go`) are separate calls and both send the home, about and product pages, so those pages are paid for twice | Up to a third of a site's input [INFERENCE] |
| Pick the cheapest provider | OpenRouter spreads calls across a model's providers; for Hunyuan 4 Flash, Tencent charges $0.035 per M input and Fireworks and DeepInfra $0.07. Pin the cheapest with OpenRouter's provider order | Up to half, same model |
| Ask fewer attributes | Skip any attribute a rule already set `high` (done); move more to rules, as `is_saas` was | Shorter prompts and answers |
| Cheap model first, bigger model only when unsure | Our verbatim-quote check is a free confidence signal: an answer with no verified quote goes to the next model up (the cascade pattern, FrugalGPT) | Most of the bigger model's cost |
| Batch API | Half price on Anthropic, OpenAI, Google and OpenRouter, within 24 hours | 50% |
| Prompt caching | Make the system prompt fixed and put everything that varies in the user message; cache hits cost 2 to 10% of input on DeepSeek, Gemini and Anthropic (Tencent: $0.0015 against $0.035), and are free with vLLM. Today the classification prompt lists only the attributes still open for that site, so it differs per site and never caches; it is about 7,500 characters plus a 4,400-character JSON schema, about 3,000 tokens of every call | Most of the system prompt's cost |
| One call per unique bundle | Sites that redirect to the same final domain, or franchise and template sites with the same text, share one call by content hash | Small, unmeasured |
| Reasoning off | `PAGELODE_LLM_NO_THINKING=true` sends `reasoning: {enabled: false}`; only for models that can think, others reject the call | Hunyuan 4 Flash: about $55k to $6.6k for 30M sites, at a higher score |

## How search and extraction APIs cut tokens

All four send the model only the passages that answer a question, not whole pages. Our snippet decisions step already works this way; classification and extraction do not.

| Service | What it does | Reported result |
|---|---|---|
| Keenable, Dynamic Snippets | Splits a page into overlapping chunks, scores every token for the query with a small token classifier, keeps a few contiguous spans; thresholds are relative to the page's best score, so a weak page keeps less | About half the tokens with more of the answer kept; 913 of 21,480 tokens on a 22-page paper |
| Parallel, Extract | Takes an `objective` and 2 to 3 short `search_queries` and returns ranked excerpts, skipping boilerplate; `max_chars_total` caps the total; without an objective it returns the whole page, boilerplate included | Not published |
| Exa, Highlights | A model reads each page against the query and returns extractive passages; Dynamic Highlights shares one budget across pages, taking more from strong pages | 500 characters of highlights match the first 8,000 characters of text (16x fewer tokens); dynamic cuts 95% against full pages |
| Jina, Reader | Cleans before the model sees anything: keep only `X-Target-Selector` (`article`, `main`), drop nav, footer and sidebars, strip images, a token budget per request; ReaderLM-v2 (1.5B) turns HTML into markdown or JSON | Cleaning only; no query-aware cut |

**Applied and measured** (Hunyuan 4 Flash, thinking off, same 2,081 judged sites): repeated lines and cookie banners dropped, over-budget pages keep their most relevant blocks, integrations asked inside classification, the cheapest provider first, and fixed instructions sent with a `cache_control` marker. Cost per site fell from 320 to about 124 millionths of a dollar on the same sites; the lean prompts alone scored 68 against 69. Tencent caches only with the marker (0 cached tokens without it, 2,816 of 2,922 with it). The answer form (JSON schema) is not billed and the model does not read it, so lists in the instructions are not sent twice.

**What we copy, cheapest first:**

1. **Clean like Jina:** drop `nav`, `header`, `footer` and lines repeated across a site's pages before building the bundle. No model, no accuracy risk.
2. **Select like Exa and Keenable:** for each question group (company type, regions, customers), keep the paragraphs that match its keywords, as the snippet decisions step does, within one budget per site that takes more from strong pages. Deterministic first; an embedding or small reranker only if keywords miss.
3. **Ask once:** one call per site with the selected passages, instead of classification and extraction sending the same pages twice.

## Model test, 2,081 judged sites

Six cheap models labelled the same 2,081 live sites from the 10k batch; Claude Opus and Sonnet judged every answer. Score is the balance of right answers and things found, 0 to 100, over the 17 signals the LLM decides; cost is the measured cost per site scaled to 20M live sites.

| Model | Thinking | Score | 30M run |
|---|---|---|---|
| Hunyuan 4 Flash (`tencent/hy4-flash`) | off | 69 | about $6.6k |
| Qwen 3.8 Flash | off | 68 | about $15.1k |
| Ling 3.0 Flash | on | 61 | about $5.0k |
| Solar Mini 4.5 | on or off | 59 | about $1.0k |
| Ling 3.0 Flash | off | 57 | about $2.4k |

- **Dropped:** Ling 3.0 Tiny (one site every 8 seconds), Ling 3.1 Flash (its one provider refused almost every call), Qwen 3.7 Flash (its provider has no strict JSON schema, which we require).
- **Hardest signals for every model:** job titles (best 45) and integrations (best 32).

## What practitioners say

No Reddit thread reports a pipeline like ours at 20M sites; these points are from blogs, papers and Hacker News write-ups.

- **Rules and selectors first, LLM for the failures.** Each LLM call costs money and seconds; a selector costs nothing. This is our [ADR 0008](../decisions/0008-rules-first-then-llm.md).
- **Hybrid beats all-API:** teams that send simple, high-volume classification to a local model and hard cases to an API report 40 to 70% savings.
- **Input volume drives cost:** a million-post classification costs $21 to $41 on cheap models, almost all of it input.
- **Distil the LLM into a small model:** a URL classifier trained on LLM labels was 175 times smaller with about the same accuracy (Vörös et al.); guided distillation reports 25 times lower cost than the LLM (PGKD, EMNLP 2024). Weak supervision (Snorkel) combines rules and embeddings the same way.
- **A page classifier API** (Apify) charges $3 to $8 per 1,000 sites, which is $60k to $160k for 20M: building our own is far cheaper.

## Recommended order

1. **Shrink the input** (snippets, navigation stripped, a 1,500-token budget): code only, no spend. Phase 2a.
2. **Test the models:** done on 2,081 judged sites (Model test above); Hunyuan 4 Flash with thinking off leads. Re-run it after step 1 to confirm the score holds on the smaller input. Phases 2a and 1g.
3. **Batch the winner** for the pilot.
4. **Train the negative classifier** on the pilot's LLM answers, once there are enough labelled sites.
5. **Self-host** only if the pilot's LLM bill still justifies it and the H100 benchmark beats the batch price.

With steps 1 to 4, the run's LLM bill could fall from about $5k to about $1.5k on Haiku or Flash-Lite batch (about 10B in, 4B out) [INFERENCE].

## Sources

- [Claude pricing](https://platform.claude.com/docs/en/about-claude/pricing), [Gemini API pricing](https://ai.google.dev/gemini-api/docs/pricing), [GPT-5.4 nano](https://developers.openai.com/api/docs/models/gpt-5.4-nano), [OpenRouter batch API](https://openrouter.ai/blog/announcements/batch-api)
- [Cheapest inference provider for open-weight models](https://andrew.ooo/answers/cheapest-inference-provider-for-open-weight-models-2026/), [LLM inference cost comparison](https://www.digitalocean.com/community/tutorials/llm-inference-cost-comparison), [BenchLM pricing](https://benchlm.ai/llm-pricing)
- [Batch and flex pricing across providers](https://www.beri.net/article/llm-batch-vs-flex-vs-priority-pricing-openai-anthropic-gemini-bedrock-2026), [How to cut your LLM API bill](https://www.developersdigest.tech/blog/how-to-cut-llm-api-bill-2026)
- [Self-hosted LLM vs API break-even](https://renezander.com/guides/self-hosted-llm-vs-api/), [Should you self-host inference](https://theaiengineer.substack.com/p/should-you-self-host-inference)
- [Keenable Dynamic Snippets](https://keenable.ai/blog/keenable-snippets-full-page-cost-reduction), [Parallel Extract best practices](https://docs.parallel.ai/extract/best-practices), [Exa Highlights](https://exa.ai/docs/search/highlights), [Jina Reader](https://jina.ai/reader/), [ReaderLM-v2](https://huggingface.co/jinaai/ReaderLM-v2)
- [FrugalGPT](https://arxiv.org/abs/2305.05176), [Routing and cascading survey](https://arxiv.org/pdf/2603.04445)
- [Web content filtering through knowledge distillation](https://arxiv.org/abs/2305.05027v2), [PGKD, EMNLP 2024](https://aclanthology.org/2024.emnlp-main.215), [Snorkel](https://arxiv.org/pdf/1711.10160), [Liger](https://arxiv.org/pdf/2203.13270.pdf)
- [The cheapest way to classify 1,000,000 posts](https://opentweet.io/jev/classify-a-million-posts), [Classifying 42M Hacker News posts with small models](https://www.skysight.inc/blog/hacker-news-aviation), [Apify page classifier](https://apify.com/tidytools/ai-page-classifier), [LLM-assisted web measurements](https://arxiv.org/html/2510.08101v1)
