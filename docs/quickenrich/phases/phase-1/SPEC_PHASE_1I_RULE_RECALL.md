# 1i Rule recall

Status: Done. Work ID `1i-rule-recall`. Parity: C10.

## Goal

Raise recall on rule signals that miss evidence on pages we already crawl, without dropping precision under 80% on either test set.

## How it is scored

- Model-ladder: `bin/quickenrich-audit check --run <model-ladder> --detect <tmp>`; rules tuned on even `company_id`, odd reported beside it.
- Fresh: `batch10k-fixed-20261117` minus the 259 sites shared with model-ladder (569 sites with answers). It judges `has_newsroom`, `has_esg`, `has_reviews`, `has_mobile_app` and the affiliate program only.
- Each miss was sorted by the audit outcome: `rule_miss` (the judges quoted a crawled page or link) is fixed here; `crawl_miss` (only on a page the judges fetched) is listed under Crawl gaps.

## Scope

| Signal | Rule gap | Fix |
| --- | --- | --- |
| `has_booking_calendar` | "Book now", "Reserve a table", "Book your stay" and reservation engines | Reservation anchors in 13 languages; 25 booking engines (Fresha, Doctolib, SynXis, TheFork and others) |
| `has_careers_page` | "Vacancies", "Employment", "Kariéra", `careers.` subdomains | More paths, subdomains and anchors; legal and agency anchors denied ("Employment Law") |
| `has_google_reviews` | "Google reviews" text, "avis Google", "4.9 on Google", reviewer profile links | Text rule with service and blog skips; `maps/contrib` and review search links |
| `hq_phone` | National numbers on `.com` sites, unlabelled home page numbers, more labels | Country named in the footer or address sets the region; home body numbers at a low score; trunk-0 national formats; more label words |
| `has_newsroom` | "Media releases", Dutch, Nordic and Turkish press words, a nav link named "Press" | More anchors and paths; bare press words only as the whole link text; press machines denied |
| `has_esg` | Spanish, Portuguese, Turkish, Scandinavian and German responsibility words | More anchors, paths and headings |
| `offers_demo` | "Agende uma demo", "Demo anfordern", "Free demo" | Demo phrases in 8 languages; demo anchors only on own links; tag and blog slugs skipped |
| `has_free_trial` | "Testphase starten", "essai gratuit", "free for 30 days" | Trial phrases in 10 languages; "risk free for 30 days" skipped |
| `has_knowledge_base` | "Hilfe-Center", `/ayuda`, `/hilfe`, "documentation" | More paths and anchors; legal and accessibility links skipped |
| `has_affiliate_referral_reseller_program` | `/refer-a-friend`, `/partner-program`, `/freunde-werben` | More program paths |
| `has_reviews` | Avis Vérifiés, ProvenExpert, Feefo, eKomi, Kiyoh, Trusted Shops widgets | More vendors |

- Not shipped: a true `has_google_reviews` also setting `has_reviews`. It was right 39 times and wrong 18 (68%), under the 80% bar.
- Not changed: `has_mobile_app`; its misses are app mentions without a store link, too loose to rule on.
- `has_knowledge_base`: 35 of its 61 misses are FAQ pages the judges count as a knowledge base. The spec keeps `has_faq` as its own attribute, so FAQ pages are not added here; the judge question conflicts with the spec.

## Crawl gaps (not fixed here)

| Signal | Page kinds holding the missed evidence |
| --- | --- |
| `has_reviews`, `has_google_reviews` | Reviews and testimonials pages |
| `has_newsroom` | `/news` pages listing press items |
| `has_knowledge_base` | FAQ pages |
| `has_booking_calendar`, `has_free_trial` | FAQ and plan pages |
| `has_esg`, `has_careers_page` | About pages ("om oss") and single job posts |

## Scores

Pooled precision and recall on model-ladder, before (f480d5a) and after; even and odd precision after; fresh where judged.

| Signal | Precision | Recall | Even, odd precision | Fresh precision, recall |
| --- | --- | --- | --- | --- |
| `has_booking_calendar` | 85% to 85% | 29% to 64% | 86%, 84% | not judged |
| `has_google_reviews` | 91% to 89% | 28% to 67% | 88%, 89% | not judged |
| `has_careers_page` | 89% to 88% | 66% to 80% | 88%, 89% | not judged |
| `hq_phone` | 85% to 85% | 75% to 80% | 84%, 85% | not judged |
| `has_newsroom` | 81% to 82% | 40% to 47% | 79%, 85% | 92% to 92%, 60% to 64% |
| `has_esg` | 82% to 83% | 50% to 58% | 88%, 78% | 84% to 84%, 80% to 80% |
| `offers_demo` | 84% to 85% | 59% to 63% | 94%, 75% | not judged |
| `has_free_trial` | 86% to 82% | 40% to 47% | 100%, 63% (8 items) | not judged |
| `has_knowledge_base` | 85% to 84% | 21% to 25% | 93%, 76% | not judged |
| `has_affiliate_referral_reseller_program` | 88% to 90% | 10% to 13% | 80%, 100% | 88% to 89%, 82% to 84% |
| `has_reviews` | 88% to 88% | 50% to 52% | 94%, 82% | 90% to 90%, 74% to 74% |
| `has_mobile_app` | 84% to 84% | 46% to 46% | 88%, 80% | 81% to 81%, 81% to 81% |

## Invariants the tests hold

- Every new rule has a golden case in `internal/audit/golden.json`, including a negative case for each widened rule ("Employment Law", "Printing Press", "rank #1 on Google"); `quickenrich-audit verify --golden-only` passes.

## Exit checklist

- [x] Each miss sorted into rule gap or crawl gap.
- [x] A golden case per rule.
- [x] `GUIDE_SIGNALS.md` updated per signal.
- [x] Precision 80% or more pooled on model-ladder and on the fresh set.
- [x] `make check` green and pushed.
