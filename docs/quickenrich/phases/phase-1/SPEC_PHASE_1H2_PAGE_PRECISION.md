# 1h2 Page signal precision

Status: Done. Work ID `1h2-page-precision`. Part of [1h Rule precision](README.md#1h-rule-precision); prices are 1h1. Parity: C10.

## Goal

Raise rule precision to 80% (`working`) on the page and widget signals without wrecking recall. Narrow a rule before widening it (Tom).

## How it is scored

- `bin/pagelode-quickenrich detect --in <model-ladder>/corpus/crawl --out <tmp>`, then `bin/quickenrich-audit check --run <model-ladder> --detect <tmp>`: two judges' agreed answers on 2,081 live sites, no LLM calls.
- Rules are tuned on sites with an even `company_id`; the odd half is the held-out score.

## Scope

| Signal | False positives found | Fix |
| --- | --- | --- |
| `has_booking_calendar` | "Book an appointment" on `tel:` links and contact pages; "request an appointment", `termin vereinbaren`, `pedir cita` | `booking.anchor` skips `tel:`, `mailto:` and own contact-page links; the three request phrases dropped |
| `has_knowledge_base` | PDFs under `/docs` | `/docs` files (`.pdf`, `.doc`, `.zip` and similar) are not documentation |
| `has_free_trial` | Trial wording in terms of service and licence agreements | Pages whose path names terms, agreement, legal, privacy or policy are skipped |
| `is_saas` | Shop customer logins | Never true on a Shopify or WooCommerce store |
| `has_reviews` | Self-claimed ratings ("rated 5 out of 5", "3.5 star", "4.9/5 support rating"); Podium's chat widget | `reviews.rating_text` needs a review source (review noun or platform name) near the rating; Podium needles narrowed to review URLs |
| `has_chat` | `livechat.css` on a photo host | The generic own-file rule matches scripts only |
| `has_blog` | Theme demo feeds ("Hello world!", "Post 1 Headline"); a `/blog` URL only in the sitemap with no posts | Placeholder feeds skipped; sitemap-only blog roots need post URLs |
| `certs` | "Your rights under the GDPR", "in accordance with the GDPR, you can exercise", processor agreements, "GDPR-compliant tools", processors who comply, "such as ISO 27001", `#pci-dss` inside a URL | Rights-under lead removed; tool and processor claims skipped; example and URL mentions skipped |
| `ownership_certs` | `MBE-2C` product model codes in image alts | Badge `mbe` and `wbe` must not be followed by a model code |
| `competitor_names` | "Wood pallet alternatives" | Material words count as category words |
| `has_dpa` | "UK Data Protection Act (DPA)" anchor | That anchor denied |
| Hosted platforms | Creator and salon pages on `itch.io` and `glossgenius.com` picked up the platform's help, login and blog links | `itch.io`, `zenfolio.com`, `ueniweb.com`, `glossgenius.com` added to the hosted platforms, so the subdomain is the company |
| Round 2, from the odd half: `has_knowledge_base` | Anchors to other companies' help sites, qualified anchors ("Autism Support Centre"), Zendesk ticket forms, privacy-policy text | Anchors only on own links with the phrase leading; `/requests/new` skipped; legal pages skipped for page text |
| Round 2: `is_saas` | Client logins on another company's portal | The login must be on the company's domain or a sibling brand domain (`staccard.com` and `stacapp.com`) |
| Round 2: `has_affiliate_referral_reseller_program` | `/affiliates` listing affiliated organisations, `/referrals` taking patient referrals | Those two paths need program words in the anchor or linked page title |
| Round 2: `certs` | GDPR legal-basis and requirement boilerplate, user rights in Dutch and German, CCPA policy boilerplate, bare "PCI DSS", cert services sold | Article numbers after the term, "must comply" and "in order to be compliant" skipped; multilingual rights; CCPA only as "CCPA compliant" (spec 5.3); PCI needs a claim word; service words after a cert skip it |

## Scores

Rule precision and recall on the model-ladder run, before (ddfbc17 rules) and after (f133d98). Even ids were tuned on; odd ids are held out.

| Signal | Even precision | Even recall | Odd precision | Odd recall |
| --- | --- | --- | --- | --- |
| `has_booking_calendar` | 71% to 86% | 33% to 32% | 59% to 84% | 28% to 26% |
| `has_reviews` | 78% to 94% | 49% to 49% | 81% to 83% | 56% to 50% |
| `has_free_trial` | 78% to 100% | 37% to 37% | 71% to 71% | 45% to 45% |
| `has_knowledge_base` | 67% to 86% | 20% to 20% | 48% to 50% | 22% to 22% |
| `is_saas` | 71% to 86% | 57% to 57% | 45% to 50% | 45% to 45% |
| `certs` | 67% to 86% | 63% to 61% | 59% to 61% | 68% to 65% |
| `has_blog` | 79% to 83% | 83% to 82% | 80% to 81% | 88% to 88% |
| `has_chat` | 82% to 83% | 69% to 69% | 76% to 77% | 68% to 68% |
| `ownership_certs` | 77% to 83% | 63% to 63% | 81% to 81% | 72% to 72% |
| `competitor_names` | 80% to 91% | 83% to 83% | 33% to 33% (3 items) | 100% |
| `has_dpa` | 25% to 33% (4 items) | 50% | 50% (2 items) | 50% |
| `has_affiliate_referral_reseller_program` | 75% (4 items) | 11% | 60% | 15% |

- `has_chat`: the remaining false positives are real chat loaders (Intercom, Zoho SalesIQ, Zopim, Chatwoot) the judges did not see; no rule change.
- `has_dpa`: 2 true sites in the corpus, too few to score; keep it and score it on the 1k software-heavy sample rather than drop it.
- `certs`, `has_knowledge_base`, `is_saas`: the odd half has false positive kinds the even half lacks; the LLM certs decision (with `--llm`) removes certs the company does not hold, which this rule-only score does not count.

## Round 2 scores

Round 2 studied the odd half too, so it is no longer held out; the fresh check is `batch10k-fixed-20261117` minus the 259 sites shared with model-ladder (569 sites with answers). Its judges were Opus and GPT; its questions for these signals are the same versions and wording as today's.

| Signal | Model-ladder precision, ddfbc17 to now | Model-ladder recall | Fresh precision, ddfbc17 to now | Fresh recall |
| --- | --- | --- | --- | --- |
| `certs` | 62% to 77% | 66% to 62% | 83% to 82% | 88% to 86% |
| `has_affiliate_referral_reseller_program` | 64% to 88% | 13% to 10% | 76% to 88% | 84% to 82% |
| `has_chat` | 79% to 81% | 69% | 92% to 92% | 84% |
| `has_reviews` | 79% to 88% | 52% to 50% | 90% to 90% | 77% to 74% |
| `has_knowledge_base` | 56% to 85% | 21% | not judged in the fresh run | |
| `is_saas` | 61% to 83% | 53% to 47% | not judged in the fresh run | |

- `is_saas` recall: the two lost sites are salons on `glossgenius.com` whose crawled pages were the platform's marketing pages; a salon is not SaaS, so the judges' yes there is a crawl artefact.
- `has_knowledge_base` and `is_saas` are not in the fresh run, so they are validated on model-ladder only.

## Out of scope

- Recall (1i): FAQ pages the judges count as a knowledge base, booking links on uncrawled pages.
- The judge questions in `internal/audit/definitions.json`.

## Invariants the tests hold

- Every fix has a golden case in `internal/audit/golden.json`; `quickenrich-audit verify --golden-only` passes.
- Golden cases may set `rss` (the home feed body) for feed rules.

## Exit checklist

- [x] A golden case per fix.
- [x] `GUIDE_SIGNALS.md` updated for each changed rule.
- [x] Scores before and after, even and odd halves, in the ship report.
- [x] `make check` green and pushed.
