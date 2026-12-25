# Pipeline

How a site goes from a CSV row to attributes, and how accuracy is measured. Attribute rules: [GUIDE_SIGNALS](GUIDE_SIGNALS.md). Commands, settings and output files: [GUIDE_REPO_COMMANDS](GUIDE_REPO_COMMANDS.md).

```mermaid
flowchart LR
  A[sites.csv] --> B[Phase 1: triage]
  B -->|dead, parked, blocked| S[sites table]
  B --> C[Phase 2: links and pages]
  C --> D[(crawl dir)]
  D --> E[Phase 3: detect]
  E --> F[(detect dir)]
```

- `internal/pipeline` runs crawl and detect for the CLI and the API (`crawl_sites.go`, `detect_sites.go`, `site.go`).
- Detection reads only the crawl directory, so rules and prompts re-run without re-crawling.

## Crawl

`internal/crawl` and `internal/links`: the home page plus at most one page per page type (exceptions below).

### Phase 1: triage

Code: `internal/crawl/triage.go`, `mail_dns.go`, `home_fetches.go`, `js_rendering.go`, `redirect.go`, `parked.go`, `placeholder.go`, `cloudflare.go`, `antibot.go`, `challenge.go`.

1. `lookupMail`: MX, root TXT and `_dmarc` TXT into `mail_dns`, so DNS signals work for dead sites.
2. Plain HTTP home fetch; headless render if needed.
3. Set `is_live`, `redirect_type`, `final_domain`, `is_parked_domain`, `parked_vendor`, `has_js_rendering`, `has_cloudflare`, `has_antibot_software`, `antibot_vendor`, with evidence. Flag rules: [GUIDE_SIGNALS](GUIDE_SIGNALS.md#crawlability).
4. Stop for dead, parked, blocked and unrelated-redirect sites.

### Phase 2: links and pages

A live site starts `lookupRegistration` (`internal/crawl/registration.go`) in the background before phase 2 and waits for it before the site row is written: RDAP registration date, else the first Wayback capture, into `registration`.

A live site whose home page has the Meta tag also starts `lookupAdLibrary` (`internal/crawl/ad_library.go`) the same way: one Meta ad library search for the registered final domain, live ads in every country, into `ad_libraries`. Off unless `PAGELODE_AD_LIBRARY_PROXY` is set.

Code: `internal/crawl/pages.go`, `page.go`, `pricing.go`, `sitemaps.go`, `probes.go`, `internal/links`.

Save all page and sitemap links, match them to page types, probe common paths for unmatched types, crawl the selected pages. `reviews_testimonials` and `news_press` (1i2) are never probed: they are fetched only when a link names them.

| Page type | Pages crawled |
|---|---|
| `about`, `team`, `contact`, `pricing`, `case_studies`, `partners`, `integrations`, `industries`, `trust_security_legal`, `careers`, `reviews_testimonials`, `news_press` | 1 |
| `offices_locations` | Up to 3 (`internal/links/select.go`) |
| `products_services` | Up to 5 (`internal/links/products.go`) |

| Page | How it is fetched |
|---|---|
| Non-pricing | Plain HTTP; rendered if under 100 words or triage said a browser is needed (`fetchPage`, `internal/crawl/page.go`) |
| Pricing | Rendered with monthly and annual toggles clicked, unless `PAGELODE_PRICING_RENDER=auto` or `PAGELODE_RENDER=never` |

### Browser order

Why one browser service and Lightpanda first: [0005](../decisions/0005-one-node-browser-service.md), [0006](../decisions/0006-lightpanda-before-patchright.md).

- `internal/fetch/orchestrator.go` `ExtractBrowser` runs the render stage in this order and stops at the first accepted page:

1. Lightpanda, skipped when the host is in `PAGELODE_PROTECTED_DOMAINS` or already routed to Patchright, or when `PAGELODE_LIGHTPANDA_TIMEOUT_MS=0`.
2. CapSolver first, only when Lightpanda hit a DataDome block and CapSolver is configured.
3. Patchright. A Lightpanda page that is blocked, needs a render, is thin (little text, 3+ scripts) or errored falls through to it.
4. CapSolver, when Patchright is blocked and the vendor is one CapSolver solves.

- Widget captchas on a rendered page (reCAPTCHA v2/v3, hCaptcha, Turnstile) are solved through CapSolver, the token is injected, and the form is submitted before a re-render (`browser.Solver`, `browser-service/src/render/widget.ts`). hCaptcha is detected but not yet solved. Off unless `CAPSOLVER_API_KEY` is set.
- Patchright success records the host route and clearance for later fetches; Lightpanda success records none.
- Proxy: every company site is fetched and rendered direct. When a fetch or render is blocked and `PAGELODE_PROXY_URL` is set, the host is marked (`browser.Identities.Escalate`), the same stage runs once more through the proxy, and every later fetch of that host uses it; the marked-host list holds 100,000 hosts and is cleared when full ([ADR 0020](../decisions/0020-proxy-only-after-a-block.md)).
- Saturated or unreachable Patchright returns an error to the caller instead of failing the page, so the caller can defer it.
- A node with a transport error is skipped for 15 s. When every node is skipped, a render polls `/healthz` once a second for up to 20 s (never past the page deadline) and uses the first node that answers, so a browser service restart does not fail the pages in flight (`awaitRecovery`, `internal/browser/client.go`).

### Limits and retries

Why caps instead of the spec's retries: [0011](../decisions/0011-bound-each-site-over-spec-retries.md).

| Limit | Behaviour | Setting |
|---|---|---|
| Per page | Hard timeout | `PAGELODE_PAGE_TIMEOUT` |
| Per site | In-flight fetch dropped, site finishes with what it has, `site_timeout: true` | `PAGELODE_SITE_TIMEOUT` |
| Home and selected pages | 2 retries on 429 or 5xx, capped wait | `PAGELODE_RETRY_WAIT_MAX` |
| Optional fetches | robots.txt, llms.txt, feeds, sitemap files, probes, English-home candidates: one attempt | none |
| Retry breaker | Once a page exhausts its retries, later requests to that site get one attempt | none |
| Sitemaps | File, URL and time caps; an index stops after 2 consecutive failed children | `PAGELODE_SITEMAP_MAX_FILES`, `PAGELODE_SITEMAP_MAX_URLS`, `PAGELODE_SITEMAP_BUDGET` |

On `PAGELODE_SITE_TIMEOUT`:

- Home passed triage: status `pages_crawled`; `pages_found` counts all selected pages.
- Triage unfinished: status `error`, no in-run retry. Use `--recrawl error`.

## Detection run

Order of work and precedence: [GUIDE_SIGNALS](GUIDE_SIGNALS.md#how-values-are-decided).

1. `internal/detect/run.go` runs the detectors in `registry.go` over the stored pages and links.
2. The LLM pass runs if `--llm` is set.
3. `derive` fills derived attributes (`is_saas`, `website_gaps`, `support_channels`, `is_ai_enabled`).
4. `assemble` fills `false`, `[]` and `null`, and writes evidence.

## LLM step

`internal/llm`, only with `--llm`. Calls go through OpenRouter (`internal/llm/openrouter.go`) with model `PAGELODE_LLM_MODEL`, or through the local `claude` or `pi` CLI when the model is `claude-code/<model>` or `pi/<provider>/<model>` (no API key needed). Skipped for dead, parked, blocked and unrelated-redirect sites. Why rules first: [0008](../decisions/0008-rules-first-then-llm.md); why no OpenRouter spend: [0013](../decisions/0013-llm-through-subscriptions.md).

- Cost: every OpenRouter call asks for usage (`internal/llm/cost.go`); detection sums one site's calls into `llm_cost_usd` on its detect site row, and the batch API passes it to the dashboard. Local `claude-code/` and `pi/` runs report no cost.
- Provider: OpenRouter tries the model's cheapest provider first (`PAGELODE_LLM_PROVIDER_SORT`, default `price`); the others stay as fallbacks.
- Thinking: `PAGELODE_LLM_NO_THINKING=true` turns a model's reasoning off; only for models that can reason, others reject the call.

`internal/pipeline/detect_sites.go` detects `PAGELODE_DETECT_CONCURRENCY` sites at once and writes rows in input order, so output order matches the crawl for the lockstep reader (`internal/store/lockstep.go`).

| Order | Call | Code | Runs when |
|---|---|---|---|
| 1 | Classification | `classify.go` | Home has markdown and some attribute lacks a `high` finding |
| 2 | Extraction fallback | `extract.go` | A field's keyword cue is on its pages and classification did not run; otherwise its field is asked inside classification |
| 3 | Snippet decisions | `decide.go` | At least one of six signals has candidate snippets |

### Classification

Input:

1. System message, the same for every site and sent with an OpenRouter `cache_control` marker so providers bill it at the cached rate (`classificationSystem`; Tencent caches only with the marker): answer only from the input, the definitions of every classified attribute (with the fixed lists for `company_type`, `icp_departments`, `icp_regions`), the 26-industry taxonomy, and the `integrations` field.
2. User message: a `Requested:` line naming the open attributes (and `integrations` when its cue is present), then markdown of Home, About, up to 5 Products, Pricing, Industries, up to 2 Case Studies and, with integrations, up to 2 Integrations pages; up to 20 case-study titles; compact JSON rule signals (`is_shopify`, `is_woocommerce`, `login_url`, `has_subscriptions`, `has_pricing_with_amounts`, `offers_demo`, `industries_of_customers_raw_labels`, `ai_keyword_counts`, `crypto_keyword_counts`, `icp_regions_hints`). Capped at `PAGELODE_LLM_MAX_INPUT_TOKENS`.
3. Page text is trimmed before the cap (`internal/llm/trim.go`): a line already on an earlier page of the bundle (menus, footers) or a cookie banner line is dropped; a page still over its share keeps its first block and its blocks with the most signal words (customers, pricing, platform, regions, AI, booking), in page order.

The answer form (JSON schema) only constrains decoding: the model does not read it and it is not billed, so the instructions must name every key and value list.

Output is schema-validated JSON, `{value, confidence, evidence_quotes}` per open attribute.

| Attribute | Asked when |
|---|---|
| `business_model` | No `high` finding |
| `industries_of_customers` | No `high` finding |
| `is_ai_native`, `is_ai_enabled` | The AI prefilter found an AI word |
| `company_type` | No `high` finding; `null` only when the input shows nothing about the company |
| `icp_departments`, `icp_titles`, `icp_regions` | No `high` finding |
| `is_mainly_crypto` | The crypto prefilter found a crypto word on any crawled page |

`is_saas` is a rule and is never asked. The prompt says to judge by what the company sells, prefer false or empty to guessing for yes/no and list attributes, give `business_model` and `company_type` the best-supported value whenever the input shows what the company does, and quote every positive.

Guards:

- Quotes are checked verbatim against the input. None verified gives confidence `low`, unless the value is negative with no quotes.
- `is_ai_native` true needs a verified quote matching the detect AI keyword list (`detect.MentionsAI`), else `false` (`requireNativeQuote`). It is also `false` when `company_type` is a service type (Agency, Consulting, IT Services & MSP, Professional Services, Staffing & Recruiting, Education & Training): they sell AI work, not an AI product (`nativeNeedsProduct`).

- `is_mainly_crypto` true needs a verified quote naming a crypto word (`detect.MentionsCrypto`), else `false` (`requireCryptoQuote`).
- `icp_titles` comes back as `{title, source}` pairs: an English plural title and the exact words naming it on the site. A title is kept only when its source is found in the input, case-insensitively, and that source is its proof (`decodeTitles`, `bundle.source`); organisations and bare generic words are dropped (`organisationTitle`); a low-confidence answer gives `[]`; at most 8.
- A price is set only if a plan has a monthly or annual price (`hasRecurringPlan`).

### Extraction fallback

`internal/llm/extract.go`. It asks only about `integration_names`, and only when its cue is present, so most sites skip it. When classification runs, the field is asked in the same call and the integration pages join its bundle, so each page is sent once; this call runs alone only when no attribute is left to classify. Awards have no LLM fallback: Tom wants them precise and limited.

| Field | Cue pages | Gate | Result |
|---|---|---|---|
| `integration_names` | home, products, integrations | Integration wording | Adds to the rule list (names not already present, case-insensitive) or sets it when the rules found none; the quote needs `integrat`, `connect`, `sync`, `works with`, `plugin`; generic category names (payment gateways, ERPs, CRMs, travel agencies, `SCADA`, system acronym lists such as `HMI & PLC`, `DCS`, `MES`, `SIMRS / HIS`, operating systems such as `iOS` and `Android`, and "X or Y system" phrases) and names holding the site's own domain label (`ownProduct`) are dropped |

- Verification: quotes must be verbatim in the bundle (`bundle.verify`) and the name inside its quote, else dropped.
- Evidence: method `llm`, confidence `medium`, rule `llm.<attribute>`, `matched` is the quote.

### Snippet decisions

`internal/llm/decide.go`, last step. One call per site covering up to six signals whose keyword rules fail on meaning. Rules and regexes collect short candidate snippets, the model decides from only those snippets, and its verified answer replaces the rule value in both directions (`Findings.Replace`, `Findings.Remove`). The call is skipped when no signal has a candidate, and a failed call keeps the rule values.

| Signal | Candidates | Question | Rule value that can be cleared |
|---|---|---|---|
| `has_booking_calendar` (`decide_booking.go`) | Links whose anchor or URL has book, reserv, appointment, schedul, agend, termin, rendez-vous, prenot, boka, bestil or a known booking host, sitemap links at most 2 path segments deep included (8 max, host hits first); body lines with booking words (4 max); the rule's own link proofs | Can a visitor book a slot or reservation online; a contact form does not count | `booking.anchor`, `booking.vendor_link`; scripts and Wappalyzer hits are never asked |
| `has_testimonials` (`decide_testimonials.go`) | Quoted lines of 40 to 400 chars or blockquotes plus the next short line as attribution; headings such as testimonials, what our customers say, reviews, kind words (multilingual) plus the text under them; the rule's own proofs | Is any snippet a customer or client testimonial attributed to a person or company | `testimonials.container`, `testimonials.heading`, `testimonials.attributed_quote`; widget vendors are never asked |
| `has_subscriptions` (`decide_subscriptions.go`) | Body lines on pricing, home and products with /mo, /mth, per month, monthly, yearly, annually, subscription, abonnement, Abo, månedlig, mensual, mensuel, monatlich; priced lines first (6 max); the rule's own proofs; pages with placeholder text (lorem ipsum) skipped | Does the company sell something billed on a recurring subscription; donations, payment plans, utility charges, other companies' subscriptions and free newsletters do not count | `pricing.plan_card_recurring_price`, `pricing.recurring_price_text`, `pricing.subscription_text`; subscription apps are never asked |
| `lowest_price_amount`, `highest_price_amount` (`decide_pricing.go`, `pricing.go`) | Pricing page lines with a currency amount, recurring lines first, FAQ lines last, with the line above as plan name, the lines below as period and a following billing note, each line sent once, add-on sections and pages with placeholder text skipped (20 max) | Plans with amount, currency and billing period, one price per plan (monthly billing preferred over annual); annual-only prices are divided by 12; utility charges, donations, commitment-term prices, per extra member prices and yearly extras beside monthly plans are not plans; of two side-by-side prices marked billed annually the higher is the monthly price | Any rule price; an empty `plans` list or only one-time plans removes both values |
| `certs` (`decide_certs.go`) | Sentences naming each cert the rules found (2 per cert); a cert with no sentence is not asked | Does the company itself hold or comply with this cert | Only removal: a cert is dropped when the model answers `holds: false` with a verified quote |
| `customer_names` (`decide_customers.go`) | Rule candidates as `section heading: raw alt text, file name or case study title` (30 max, from `customers_names.go`); the body text of pages that pass `detect.CustomerPage` (client, customer or case study URLs; 40 pages max), in chunks of 200 chars at line boundaries, short lines joined with ` / ` so lists stay together; lines of 120 characters or fewer (names, headings, logo alts) from every page come before longer paragraphs | Which candidates name a real customer organisation, written as a readable name without legal or domain suffix; the company itself, its products, tools and vendors, partners, investors, press, awards, certification bodies and bare person names are skipped; 40 names max | The whole rule list: it is replaced by the model's names, an empty answer clears it, and an answer with no verified name keeps it |
| `awards` (`decide_awards.go`) | The rule proofs; body lines on home, about and award pages (path with awards, recognition, accolades, prizes, honours, Auszeichnungen, premios, prix) that hold an award word in English, German, French, Spanish, Portuguese, Dutch, Swedish or Chinese, with the line above when both are short | Which named awards, rankings or prizes did the company itself win (at most 5; not people, clients, contests it runs, nominations, partner tiers, ratings, grants) | Only adds: verified names join the rule list |

- Budget: each signal has a character cap (booking 700, testimonials 800, subscriptions 500, pricing 800, certs 400, customers 9000, awards 3000), each snippet is at most 200 chars, and the header and footer sections of the page markdown are cut first (`bodyMarkdown`).
- Output: strict JSON schema with `answer` and `quote` per flag (`plans` for pricing, one `{cert, holds, quote}` per cert, one `{name, quote}` per customer); a section is only in the schema when it has candidates.
- Verification: a quote must be verbatim inside one candidate of its own signal (`bundle.verify`). A `true` answer without a verified quote is ignored. A `false` answer clears a rule `true` only when every proof of the rule value is in the clearable list; it needs no quote. A rule `true` that the model confirms is left as it was.
- Awards: a name counts when its quote is verbatim inside one candidate and holds the name, reduced to lowercase letters and digits (`verifiedAward`); verified names are added to the rule list, never replace it, at most 5 per site ([ADR 0023](../decisions/0023-awards-llm-decision.md)).
- Customers: a name counts when its quote is verbatim inside one candidate and the name, reduced to lowercase letters and digits, is inside that same candidate reduced the same way (`verifiedCustomer`, `letterDigits`). Evidence is one `llm.customer_names` proof per name, `matched` the verified quote. Without `--llm` the rule list stands.
- Pricing: `raw_price_text` must be verbatim in a candidate and contain the amount digits (`shownPrices`). Prices with no stated period never clear a rule value.
- Evidence: method `llm`, confidence `medium`, rule `llm.<attribute>` (`llm.pricing_amount`, `llm.lowest_price`, `llm.highest_price` for prices), `matched` is the verified quote. A cleared signal writes `false`, `[]` or `null` with no evidence.

### LLM hints

Computed on every run and sent to the LLM as `industries_of_customers_raw_labels` and `icp_regions_hints`. They are not columns.

| Hint | Code | Pages read | Method |
|---|---|---|---|
| `industry_labels` | `internal/detect/customers_industries.go` (`industryFacets`) | case_studies, industries, links | code, medium |
| `region_signals` | `internal/detect/locations_region.go` | home, pricing, `hq_phone`, `site_languages` | code, medium |

- `industry_labels`:
  - Case-study facets: elements whose `class`, `id`, `name`, `aria-label`, `data-filter`, `data-facet`, `data-taxonomy`, `data-filter-group` or `data-type` contains `industr`, `sector` or `vertical`, or a `select` whose first option says industry or sector. Option, label, li, button and link texts of 5 words and 40 chars at most, with noise ("all", "view all", counts) removed.
  - Industries page: `h2` and `h3` in main or body, outside chrome, 5 words at most, not generic.
  - Links: internal two-segment paths under `industries`, `industry`, `sectors`, `sector`, `verticals`, `vertical`, `who-we-serve`, or `solutions/<x>` if matched as an industries page. Anchor text, else the slug as words.
  - Failure mode: CSS classes containing `vertical` (`vertical-center`, `vertical-tabs`) add noise.
- `region_signals` (sent as `icp_regions_hints`):
  - `domain_tld`, `domain_country`: the final domain TLD and its country when it is a country TLD.
  - `site_languages`: the `site_languages` finding. `hreflang`: the home page `hreflang` tags in full.
  - `currencies`: counts of currency symbols (`£ € ₹ ¥ ₩ ₪ ₺ ₽`, `$` before a digit) and ISO codes on home and pricing text.
  - `phone_country`: calling code and region of `hq_phone`.

