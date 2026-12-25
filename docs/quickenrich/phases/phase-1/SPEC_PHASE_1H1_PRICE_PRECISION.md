# 1h1 Price precision

Status: Done. Work ID `1h1-price-precision`. Parity: C10.

## Goal

Raise the rule precision of `lowest_price_amount`, `highest_price_amount` and `has_subscriptions` toward `working` (80%) without losing recall, measured free with `quickenrich-audit check` on the `model-ladder` run (2,081 live sites, two agreed judges).

## Decided first

- The price columns mean recurring plan prices only, as the judge question (definition version 2) says. One-off, rent-per-unit and usage prices never set them.

## Scope

| Rule change | Why | Where |
| --- | --- | --- |
| A period read from card text away from the price is only ever `month` | "2 visits per year", "yearly update" in a card made one-off prices annual, then divided by 12 | `pricing_cards.go` (`buildCard`) |
| Monthly prices win over annual prices divided by 12 | A $5.95/year domain add-on became a $0.50 lowest price beside $7.95/month plans | `pricing_select.go` (`recurringCards`) |
| Placeholder cards and pages skipped | Theme demo pricing tables (lorem ipsum, "behind the word mountains") | `pricing_cards.go` (`planPlaceholder`), `pricing_text.go` |
| Utility charges are not plan prices | "Monthly service charge $34.25" on utility rate tables | `pricing_amounts.go` (`priceCharge`) |
| "subscription box" in an image description does not count | Packaging portfolios describe boxes they designed | `pricing_text.go` (`outsideImageText`) |
| LLM: pages with placeholder text are not sent | Demo cards were read as plans | `decide_pricing.go`, `decide_subscriptions.go` (`detect.PlaceholderText`) |
| LLM: `$5K` is 5000 | The model gave 5 for "$5K", and an answer of 5000 failed the shown-digits check | `pricing.go` (`thousandsRaw`) |
| LLM questions name utility charges, commitment-term prices, per extra member prices, other companies' subscriptions and free newsletters | Water and power rate tables, "3-year plan $87.50/mo", HelloFresh reviews | `pricing.go` (`pricingQuestion`), `decide_subscriptions.go` |

## Out of scope

- Missing higher tiers (selector widgets, toggles not rendered): recall work for 1i.

## Scores

Tuned on even `company_id`s of `model-ladder`; odd ids are held out. A second held-out set is the union of fresh sites in `llm-test`, `20261110-deep`, `pool-v2` and `deep-v2` (deduped, minus the 2,081): only 4 to 10 scored values per signal, so it is a sanity check, not a score. `batch10k-fixed-20261117` has no judged rows for these signals. LLM scores use `claude-code/haiku`; production uses the configured `PAGELODE_LLM_MODEL`. Precision / recall.

| Signal | Rules before (even, odd) | Rules after (even, odd) | With LLM after (even, odd) |
| --- | --- | --- | --- |
| `has_subscriptions` | 71/25, 76/29 | 85/25, 81/29 | 94/44, 89/43 |
| `lowest_price_amount` | 48/29, 57/41 | 71/35, 62/41 | 73/47, 74/53 |
| `highest_price_amount` | 40/24, 52/40 | 50/24, 57/40 | 81/50, 70/53 |

The LLM before these changes scored 83/44, 77/45 (subscriptions), 60/44, 63/53 (lowest) and 71/50, 65/57 (highest).

Second held-out set, all ids, before -> after (values scored): rules `has_subscriptions` 70% (10) -> 78% (9), each price 40% (5) -> 50% (4); with the LLM `has_subscriptions` 90% -> 90% (10), lowest 83% (6) -> 80% (5), highest 67% (6) -> 80% (5).

## Round 2: the production model

The decision step scored with `tencent/hy4-flash`, thinking off, through OpenRouter (Simon approved the spend). It runs only on sites with pricing or recurring-billing snippets: 441 of the 2,081 and 98 of the fresh union. Seven passes cost $0.04 in total (about $0.01 per full pass).

| Change | Why | Where |
| --- | --- | --- |
| A short billing note after a price block is joined, and a line already in a block is not sent again | "$28 $24 / monthly" lost its "Billed annually, save 14%" line, so the model took the annual price | `decide_pricing.go` (`priceBlock`, `billingNote`) |
| Of two side-by-side prices marked billed annually, the higher is the monthly-billing price | The crossed-out monthly price is not struck in markdown | `pricing.go` (`pricingQuestion`) |
| Yearly extras beside monthly plans (domains, domain privacy) are add-ons; donations and sponsorships are not plans | A $5.95/year domain privacy became a $0.50 lowest price; child sponsorships | `pricing.go` |
| The subscription question lists what does not count, adding donations, payment plans for fees and subscriptions given free | Monthly giving, lawyers' payment plans, HelloFresh reviews | `decide_subscriptions.go` |

Precision / recall, `model-ladder` even | odd, then the fresh union (all ids, values scored):

| Signal | Round 1 code on hy4-flash | Round 2 | Fresh union, round 1 -> 2 |
| --- | --- | --- | --- |
| `has_subscriptions` | 86/52 \| 78/47 | 94/49 \| 91/42 | 77% (13) -> 100% (10) |
| `lowest_price_amount` | 77/50 \| 73/50 | 90/56 \| 82/56 | 80% (5) -> 80% (5) |
| `highest_price_amount` | 76/47 \| 73/53 | 85/50 \| 77/57 | 80% (5) -> 80% (5) |

A second pass with a fresh answer cache gave the same figures within one value (highest 86 and 77, lowest 91 and 82).

## Crawl gaps

The 59 price values still wrong or missing on `model-ladder` (both halves, 33 sites), by where the judges' price sits. Not built here.

| Page shape | Values | Example |
| --- | --- | --- |
| No page typed pricing: the price is on the home, product or class page, which the decision step does not read | 36 (18 sites) | A dance school's fees on its classes page |
| On the pricing page but read wrong: team-size selectors, ranges, intro then regular price | 14 (7 sites) | "1 - 5 / 6 - 10 / 11 - 50 / enterprise" selector showing one tier per product |
| Not in the crawled HTML at all (another page or a later tab) | 7 (5 sites) | |
| Only in a data attribute of a selector or toggle widget | 2 (2 sites) | `data-price` on a user-count picker |
| Crossed-out monthly price beside the annual one | 0 left (4 values on 2 sites before round 2) | `$28` struck above `$24 / monthly billed annually` |

## Result

- `has_subscriptions` is `working` with the LLM pass on the production model, and close to it on rules alone.
- With the LLM pass, `lowest_price_amount` is above 80% on both halves; `highest_price_amount` is 85% on the tuning half and 77% (17 of 22) on the held-out half, one value short. The held-out misses are judge disagreements and price ranges (the plan schema has one amount, the lowest of a range). Rules alone stay at 50 to 71%. Keep both columns (above the 60% drop line of ADR 0010) and trust them from `--llm` runs.

## Invariants the golden cases hold

- `price-year-word-in-card-not-annual`, `price-monthly-plans-over-yearly-extras`, `price-placeholder-cards`, `subscriptions-utility-service-charge`, `subscriptions-box-in-image-alt` in `internal/audit/golden.json`.

## Exit checklist

- [x] Golden cases added and `verify --golden-only` green.
- [x] `GUIDE_SIGNALS.md` Pricing section updated.
- [x] Prices at 80% precision, or a proposal: lowest at 80% on both halves with the production model; highest 85% and 77%, kept and trusted from `--llm` runs (Result above).
- [x] Crawl gaps counted (Crawl gaps above).
