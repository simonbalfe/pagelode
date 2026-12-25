# Detect

Phase 3: turns one stored crawl snapshot (site, pages, links) into one attribute row plus evidence. Rules only; the LLM pass plugs in through the `Classifier` interface (`internal/llm`). Re-runs on saved pages without re-crawling.

## Structure

### Core

- `attributes.go`: `Attributes`, the output column list (66 rows) and `Version`. A new attribute starts here, plus a `definitions.json` entry in `internal/audit`.
- `run.go`: `Run` (detectors, then the classifier, then `derive`, then `assemble`) and `ClassifiedAttributes`, the values only the LLM sets.
- `registry.go`: `Detectors`, the detector order, and `derive` (`is_ai_enabled`, `website_gaps`, `support_channels`, `is_saas`).
- `findings.go`: `Findings`, the precedence collector: `Set`, `Replace` (snippet decisions), `Unknown` with a `null_reason`.
- `override.go`: `Remove` and `CertMentions`, used by the LLM step.
- `assemble.go`: fills unset values (`false`, `[]` or `null`), `requiredPages`, and writes the evidence rows.
- `tally.go`: collects proofs for one attribute and sets it at the best confidence.
- `inventory.go`: `detectLinkInventory`, the link-driven detectors run over one shared view of the site's links and pages.
- `linkrule.go`, `links.go`: `linkRule` (subdomain, path and anchor matching with deny lists) and link helpers; `linkProof`, `linkRule.proof`.
- `pagetype.go`: checks a page really is a partners, integrations or case studies page before it counts.
- `relevant.go`: `RelevantLink`, the links worth keeping under `PAGELODE_LINKS=relevant`.
- `cache.go`, `text.go`, `pages.go`, `domains.go`, `jsonld.go`, `assets.go`, `headers.go`: shared inputs: parsed documents and page text (cached per page), text search with `find` and `gated`, page and domain helpers, JSON-LD, script and asset URLs, cookie names.
- `signatures.go`, `technologies.go`: vendor signatures over HTML, scripts, headers and cookies, and Wappalyzer fingerprints.

### Detectors, by topic

| Files | Attributes |
|---|---|
| `crawlability.go` | `is_live`, `is_parked_domain`, `final_domain` (copied from the crawl) |
| `widgets.go`, `widgets_support.go`, `widgets_booking.go`, `widgets_login.go`, `widgets_ads.go`, `widgets_gaps.go` | `has_chat`, `support_channels`, `has_booking_calendar`, `has_login`, `ad_pixels`, `ad_library_ads`, `website_gaps` |
| `content_blog.go`, `content_feed.go`, `content_updates.go` | `has_blog`, `blog_last_post_date`, `last_website_update` |
| `content_newsletter.go`, `content_newsroom.go`, `content_youtube.go`, `content_academy.go`, `content_knowledge.go` | `has_newsletter`, `has_newsroom`, `has_youtube_channel`, `has_academy`, `has_knowledge_base` |
| `content_comparison.go`, `content_personas.go`, `content_languages.go` | `has_comparison_pages`, `competitor_names`, `has_persona_pages`, `site_languages` |
| `product_ai.go`, `product_crypto.go` | AI and crypto prefilters before the LLM: `is_ai_native`, `is_ai_enabled`, `is_mainly_crypto` |
| `product_api.go`, `product_mcp.go`, `product_demo.go`, `product_trial.go`, `product_mobile.go`, `product_integrations.go`, `product_saas.go` | `has_api_docs`, `has_mcp`, `offers_demo`, `has_free_trial`, `has_mobile_app`, `integration_names`, `is_saas` |
| `pricing.go`, `pricing_cards.go`, `pricing_amounts.go`, `pricing_select.go`, `pricing_text.go` | `has_subscriptions`, `lowest_price_amount`, `highest_price_amount` |
| `commerce_platforms.go` | `is_shopify`, `is_woocommerce` |
| `reviews.go`, `reviews_rating.go`, `reviews_google.go` | `has_reviews`, `has_google_reviews` |
| `trust_certs.go`, `trust_awards.go`, `trust_awards_list.go` (with `award_terms.csv`), `trust_awards_named.go`, `trust_dpa.go`, `trust_esg.go` | `certs`, `awards`, `has_dpa`, `has_esg` |
| `corporate_careers.go`, `corporate_programs.go` | `has_careers_page`, `ats_vendor`, `has_affiliate_referral_reseller_program` |
| `locations_phone.go`, `locations_region.go` | `hq_phone` and region hints for the LLM |
| `customers.go`, `customers_names.go`, `customers_names_clean.go`, `customers_case_studies.go`, `customers_industries.go` | `customer_names`, `has_case_studies`, industry hints for `industries_of_customers` |
| `ownership.go` | `ownership_certs` |
| `dns.go`, `dns_mail.go`, `dns_outreach.go`, `dns_verifications.go`, `dns_registration.go` | `email_provider`, `email_security_gateway`, `email_senders`, `dmarc_policy`, `runs_cold_email`, `domain_verifications`, `dns_provider`, `domain_age` |

`has_testimonials` and the classified attributes (`business_model`, `company_type`, `icp_*`, `industries_of_customers`) are set by the LLM step.

### Tests

- `*_test.go` beside the detector, only for rules that must hold. Rule fixes are proved by golden cases in `internal/audit/golden.json` (`quickenrich-audit verify --golden-only`).

## Architecture

```
model.Snapshot (crawl output)
  -> Detectors, in order        rules; each sets values with Findings.Set and a proof
  -> Classifier (--llm only)    internal/llm; classification, extraction fallback, snippet decisions
  -> derive                     values built from other values
  -> assemble                   row + evidence; false, [] or null with a null_reason
```

- **Precedence:** `Findings.Set` keeps the higher confidence; the LLM's snippet decisions use `Replace`.
- **Evidence:** every true value carries proofs naming their `rule` (`<topic>.<rule>`) and the exact `matched` trigger.
- **Unknown:** `null` only when the pages that decide the value were not fetched (`requiredPages`) or a lookup failed.

## More detail

- [Signals](../../docs/guides/GUIDE_SIGNALS.md): every attribute's rules, searched by heading.
- [Pipeline](../../docs/guides/GUIDE_PIPELINE.md#detection-run): the detection run and the LLM step.
- [Audit](../../docs/guides/GUIDE_AUDIT.md): golden cases and scorecards.
