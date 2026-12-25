# Website Crawl & Attribute Detection Spec

October 28, 2026. Source: spec sent by Tom (QuickEnrich). Reproduced here as the build reference for this repository.

## 1. Overview

Goal: crawl the ~30 million websites in `all_company_crawl`, scrape each site's home page plus its most important pages (the 11 page types), and flag 68 attributes per site from what was scraped.

| Measure | Estimate | Basis |
|---|---|---|
| Websites | 30M | all_company_crawl |
| Live sites | ~18 to 21M | 60 to 70% of a large domain list is typically still live |
| Page fetches | ~80 to 95M | Home page for all 30M, plus ~3 more pages per live site on average |
| Throughput to finish in 30 days | ~35 pages/second sustained | ~90M / 2.6M seconds |
| Links saved | ~4B rows | ~200 unique links per live site after de-duplication |
| Raw HTML | ~22 TB raw, ~3 to 4 TB compressed | ~250 KB per page, zstd/gzip |
| Markdown | ~1.5 TB | ~15 KB per page |
| Attribute rows | 30M (wide table) + ~2B (evidence) | 68 attributes per site |

Bulk data (links, pages, HTML) lives in object storage and a warehouse, not the operational database; a real job queue instead of polling the table; headless rendering only when needed (10 to 20x a plain fetch); an LLM pass kept small and skipped where rules decide.

| Phase | Input | What it does | Writes to |
|---|---|---|---|
| 1. Home page triage | all_company_crawl.website | Fetches the home page; decides live, redirected, parked, JS-rendered, bot-protected, Cloudflare. Stops if dead, parked, or blocked | all_company_crawl (status + flags), crawl_pages (home page) |
| 2. Link discovery and page crawl | Saved home page | Extracts every link, saves them all, matches them to the 11 page types by URL and anchor text, then crawls the chosen pages | crawl_links, crawl_pages |
| 3. Attribute detection | Saved pages and links | Runs the 68 attribute detectors (code, link, text, LLM) | crawled_company_attributes |

Detection is a separate phase so attributes, rules, and prompts can be re-run across every saved site without re-crawling. Phase 1 produces is_live, redirect, is_parked_domain, has_js_rendering, has_antibot_software, has_cloudflare; they are stored on the site row and copied into crawled_company_attributes.

### 1.1 Build order

1. Schema and storage.
2. Phase 1 + job queue.
3. Pilot on 10,000 random sites: measure live/dead/parked/blocked rates, pages found per type, fetch times, storage per site.
4. Phase 2; re-run on the pilot; hand-check page-type matches on 200 sites.
5. Phase 3 rules (5.1 to 5.9); hand-label 200 pilot sites; measure precision per attribute.
6. Phase 3 LLM pass (5.10), sized by pilot cost.
7. Scale out in batches of ~1M sites.

## 2. Data model

| Table | Grain | Purpose |
|---|---|---|
| all_company_crawl (existing, add columns) | 1 row per website | Crawl status, phase 1 flags, pointer to latest crawl |
| crawl_links | 1 row per link found, per crawl | Every link from the home page and crawled pages, with page-type matches |
| crawl_pages | 1 row per fetched page, per crawl | Page metadata, markdown, pointer to stored raw HTML |
| crawled_company_attributes | 1 row per website | All attribute values, one column per attribute |
| crawled_company_attribute_evidence | 1 row per website per attribute | Confidence, method, evidence behind each flag |

Every crawl gets a new crawl_id (UUID). Child rows carry it.

### 2.1 Columns added to all_company_crawl

crawl_status (pending, queued, in_progress, pages_crawled, detected, dead, parked, blocked, error), current_crawl_id, crawl_attempts (stop retrying at 3), last_error, crawl_started_at, crawl_finished_at, detected_at, next_crawl_at, is_live, http_status, final_url, final_domain, redirect_type (none, same_site, same_domain_path, other_domain), is_parked_domain, parked_vendor, has_js_rendering, has_antibot_software, antibot_vendor, has_cloudflare, pages_found, pages_crawled, site_language, english_url.

### 2.2 crawl_links

Save all links, internal and external. Columns: link_id, company_id, crawl_id, source_url, source_page_type, href_raw, url_normalized (absolute, lowercased host, no fragment, utm_*/gclid/fbclid removed, trailing slash removed), link_domain (registered domain), is_internal (same registered domain as final_domain; subdomains internal), anchor_text (visible text trimmed; fallback aria-label, title, wrapped image alt), region (header, nav, footer, body, sitemap), matched_page_types, match_source (url, anchor, both), matched_keywords, selected_for_crawl, discovered_at.

De-duplicate per site: store each (crawl_id, url_normalized, anchor_text) once, keep first source_url and region, add seen_on_pages count.

### 2.3 crawl_pages

page_id, company_id, crawl_id, page_type (home, one of the 11 types, other for probes), requested_url, final_url, http_status, fetch_method (http or headless), fetch_ms, title, meta_description, markdown, html_path, response_headers, script_hosts, word_count, content_hash, error, fetched_at.

Raw HTML is required: store compressed in object storage, one file per page, keyed `<crawl_id>/<company_id>/<page_type>.html.zst`.

### 2.4 crawled_company_attributes and crawled_company_attribute_evidence

crawled_company_attributes: company_id, crawl_id, detected_at, detector_version, one column per attribute. Booleans are nullable tri-state (null = could not determine; only write false when the relevant pages were fetched successfully). Lists are arrays. Pricing objects split into lowest_price_amount, lowest_price_currency, lowest_price_period, lowest_price_unit and the same four for highest_price_*.

crawled_company_attribute_evidence: company_id, attribute, crawl_id, confidence (high, medium, low), method (code, link, text, llm, external, derived), evidence (list of {url, snippet or selector}; required whenever value is true), detector_version, computed_at.

### 2.5 Where each table lives at 30M scale

all_company_crawl in the operational database; crawl_links and crawl_pages as Parquet in object storage batched per ~10,000 sites, queried through a warehouse; raw HTML compressed in object storage; attributes in the warehouse. Workers buffer rows and flush per batch. Postgres is fine for the 10,000-site pilot; the writer destination must be swappable.

## 3. Phase 1: home page triage

### 3.1 Steps

1. Queue the work (scheduler batches pending rows to a job queue).
2. Normalize the website: strip paths, query strings, whitespace; lowercase host. Try `https://<host>`, then `https://www.<host>` (or without www), then `http://`.
3. DNS lookup (A/AAAA and NS) through a caching resolver. NXDOMAIN → dead, stop. Keep NS records.
4. Plain HTTP fetch: current desktop Chrome UA, 15 s timeout, up to 10 redirects; record final URL, status, headers, cookies.
5. Headless render only when the plain fetch shows: under 300 words of visible text, an empty mount node (#root, #app, #__next), a `<noscript>` JavaScript warning, or a bot challenge. Otherwise has_js_rendering = false and third-party hosts come from `<script src>`.
6. Set the flags, then the status.
7. Save the home page to crawl_pages (page_type = home); upload compressed raw HTML (and rendered DOM).

### 3.2 Flags and rules

| Flag | Rule | Effect |
|---|---|---|
| is_live | true if final response 2xx, not parked or placeholder, rendered text ≥ 50 words. false for DNS failure, connection refused, TLS failure on all variants, timeout on all variants, or final 4xx/5xx without a bot challenge | false → dead, stop |
| redirect_type | identical host = none; only scheme or www differs = same_site; same registered domain, different path or subdomain = same_domain_path; different registered domain = other_domain | other_domain: continue on the final domain |
| is_parked_domain | Redirect chain or NS on a parking provider, or parking text (5.1) | true → parked, stop |
| has_antibot_software | Vendor signatures or a challenge page (5.1). If plain fetch challenged, retry headless; continue headless if it gets through | Still challenged → blocked, stop. Store antibot_vendor |
| has_cloudflare | server: cloudflare or cf-ray header, Cloudflare cookies, or Cloudflare NS (5.1) | Informational |
| has_js_rendering | Plain word count < 30% of rendered, or plain < 100 while rendered > 300 | true → phase 2 fetches headless |

### 3.3 Status transitions

pending → in_progress; in_progress → dead/parked/blocked (still write flags); in_progress → pages_crawled (phase 2 finished, even if some pages failed); in_progress → error → pending with backoff until crawl_attempts = 3; pages_crawled → detected; terminal → pending on scheduled recrawl. Retry dead sites once after 24 hours.

### 3.4 Non-English sites

1. Detect language from `<html lang>`, else a language detector on rendered home text. Non-English if result does not start with `en`. Store site_language.
2. English version: `<link rel="alternate" hreflang="en…">` (or x-default pointing to English); otherwise test `<origin>/en/`.
3. Accept only if 200, not soft 404, content_hash differs from home, detected language English. Store english_url.
4. If found, save it as home (keep original as home_original) and run phase 2 link extraction from it.
5. Else crawl in its own language.

robots.txt is not obeyed: fetched and saved for reference only.

## 4. Phase 2: link discovery and page crawl

### 4.1 Extract and save links

Parse the home page (rendered DOM if has_js_rendering). Take every `<a href>` and `<area href>`. Skip only `javascript:` and bare `#`. Keep `mailto:` and `tel:` with is_internal = false. Region from nearest ancestor: `<header>`/role=banner → header; `<nav>`/role=navigation → nav; `<footer>`/role=contentinfo → footer; else body. Hidden nav menus still count. Normalize, de-duplicate, bulk insert. Also fetch /robots.txt, /sitemap.xml (follow indexes, max 5,000 URLs), /llms.txt. Sitemap URLs go to crawl_links with region = sitemap.

### 4.2 Match links to page types

Internal links only. URL match: split path on / - _ . into tokens; match whole tokens or token sequences (about-us matches "about us"; team must not match steam); only the first two path segments count. Anchor match: lowercase, word-boundary; anchors over 6 words are ignored.

| Page type | Keywords | Exclude / notes |
|---|---|---|
| About | about, about us, mission, story, our story, history, who we are, whoweare, company, our company | company alone only in header/nav/footer |
| Team | team, our team, leadership, management, leaders, executive, executives, officers, governance, board, personnel, founder, founders, providers, people, our people | people/team in product names under a Products menu: ignore |
| Products/Services | products, product, services, service, solutions, solution, platform, features, what we do, offerings | Up to 5 pages: index plus top child links in the same menu |
| Contact Us | contact, contact us, get in touch, reach us, talk to us | contact sales still Contact; prefer plain contact link |
| Offices/Locations | office, offices, location, locations, find a store, store locator, stores, branches | |
| Pricing | pricing, plans, plans and pricing, subscriptions, prices, rates | Ignore anchor subscribe alone |
| Case Studies/Customers | case studies, case study, customers, clients, customer stories, success stories, our work | customer login/portal/support → not this type |
| Partners | partner, partners, partner program, affiliate, affiliates, reseller, resellers | technology partners → Integrations |
| Integrations | integrations, integration, technology partners, apps, connectors, marketplace | apps only when anchor also matches or link is in nav |
| Industries | industry, industries, sectors, verticals, who we serve | Also accept /solutions/<industry-name> children when no index page |
| Trust/Security/Legal (recommended 12th type, section 7) | security, trust, compliance, legal, privacy, dpa | |

### 4.3 Choose the page to crawl per type

Score: URL keyword match +3; anchor keyword match +3; region header/nav +2; footer +1; path depth 1 +2, depth 2 +1; same host as final_url +1. Ties → shorter URL. Caps: 1 per type, Products/Services up to 5, Offices/Locations up to 3. Same URL winning two types: crawl once, record both. No link: check sitemap URLs with the same rules, then probe /about, /about-us, /team, /products, /services, /contact, /locations, /pricing, /customers, /case-studies, /partners, /integrations, /industries. Accept a probe only if 200 and not a soft 404 (title/H1 lacks "not found"/"404", content_hash differs from home).

### 4.4 Crawl the selected pages

Headless if has_js_rendering, else http (fall back to headless if < 100 words). Pricing pages always headless (monthly/annual toggles). Save each page with markdown, raw HTML and rendered DOM, headers, script_hosts. Save links found on crawled pages but do not follow them (depth = home + one hop). Update pages_found, pages_crawled; status pages_crawled. Zero matched pages still finishes. Markdown keeps header/footer text in a separate section, image alt inline as `[img: alt text]`, strips cookie-banner text.

### 4.5 Crawl operations

Per-domain concurrency 1, 1 to 2 s apart (randomized). Global ~35 pages/s. Timeouts 15 s plain, 10 s network-idle headless, 60 s hard cap per page. Max 5 MB HTML; skip non-HTML content but keep the link. Retries on 429/5xx: 2 retries (5 s, 30 s), honor Retry-After. Same Chrome UA for plain and headless. Datacenter proxies by default; residential only for the blocked retry queue. Recrawl every 90 days for detected sites, 30 days for dead/parked. All writes keyed by crawl_id; restarts delete partial rows. Log per page: URL, status, method, ms, bytes, error; per site: phase timings. robots.txt not obeyed. Cap concurrent requests per hosting provider/IP (e.g. 20); shuffle the queue. Run in batches of ~1M. Health targets: < 10% blocked, < 5% error, ≥ 1 non-home page on ≥ 80% of live sites.

## 5. Phase 3: attribute detection

Runs on pages_crawled sites; reads only crawl_pages and crawl_links; writes one row per site; sets detected. Detector order: code fingerprints → link rules (href = high, anchor-only = medium) → text rules → LLM pass → external lookups. A lower-priority detector never overrides a high-confidence result from a higher one. Text normalization: lowercase, collapse whitespace, normalize nbsp and hyphens; exclude cookie-banner and embedded privacy-policy text; word boundaries on all regexes.

### 5.1 Site-wide technical signals

**has_js_rendering**: plain vs rendered word count; markers: empty mount node, noscript JS warning, body text under 50 words. `__NEXT_DATA__`/`__NUXT__` alone do NOT count. True if plain < 30% of rendered, or plain < 100 while rendered > 300.

**has_cloudflare**: headers `server: cloudflare`, `cf-ray`, `cf-cache-status`; cookies `__cf_bm`, `cf_clearance`, `__cflb`; NS ending `ns.cloudflare.com` → high. `/cdn-cgi/` in HTML alone → medium.

**has_antibot_software**: Cloudflare challenge (title "Just a moment…", `/cdn-cgi/challenge-platform/`, `cf-mitigated: challenge`), Turnstile (`challenges.cloudflare.com/turnstile`), Akamai Bot Manager (cookies `_abck`, `bm_sz`), HUMAN/PerimeterX (cookies `_px*`, `px-captcha`, `client.perimeterx.net`), DataDome (cookie `datadome`, header `x-datadome`, `captcha-delivery.com`), Imperva/Incapsula (cookies `incap_ses_*`, `visid_incap_*`, header `x-iinfo`), Kasada (`x-kpsdk-*` headers), AWS WAF (`aws-waf-token`, `x-amzn-waf-*`), Sucuri (`x-sucuri-id`, `server: Sucuri/Cloudproxy`). True on any signature OR 403/429/503 with a challenge body. Store antibot_vendor and blocked. Cloudflare presence alone is NOT antibot.

**is_parked_domain**: redirect chain/final host on sedoparking.com, parkingcrew.net, bodis.com, above.com, dan.com, afternic.com, hugedomains.com, godaddy.com/domainsearch, undeveloped.com; NS on sedoparking, bodis, parkingcrew, above.com; text "this domain is for sale", "buy this domain", "domain may be for sale", "related searches", "sponsored listings". Store parked_vendor. Separately flag is_placeholder ("Welcome to nginx", "Apache2 Default Page", "Index of /", "coming soon", "under construction").

**Third-party widgets** (every crawled page, aggregate to site level):

- has_chat: Intercom (widget.intercom.io, js.intercomcdn.com), Drift (js.driftt.com), HubSpot chat (js.usemessages.com), Zendesk (static.zdassets.com/ekr/snippet.js), LiveChat (cdn.livechatinc.com), Tawk.to (embed.tawk.to), Crisp (client.crisp.chat), Tidio (code.tidio.co), Freshchat (wchat.freshchat.com), Qualified (js.qualified.com), Olark, Gorgias, Ada (static.ada.support), LivePerson, Salesforce Embedded Service (embeddedservice), Front Chat. True on any script match.
- has_cookie_consent_mechanism: OneTrust (cdn.cookielaw.org, otSDKStub), Cookiebot (consent.cookiebot.com), TrustArc (consent.trustarc.com), Osano (cmp.osano.com), Usercentrics, Didomi, Quantcast Choice, CookieYes (cdn-cookieyes.com), Termly (app.termly.io), iubenda, Complianz, Klaro; Google Consent Mode `gtag('consent','default'`. Script = high. Text-only banner (cookie text plus accept/reject/preferences buttons in rendered DOM) = medium.
- has_ecommerce: Shopify (cdn.shopify.com, Shopify.theme), WooCommerce (woocommerce body class, wc-ajax), BigCommerce, Magento/Adobe Commerce (Mage., mage/), Salesforce Commerce Cloud (demandware), Wix Stores, Squarespace Commerce, PrestaShop, Shopware, Ecwid, Snipcart; JSON-LD Product with offers.price. Text fallback: links /cart, /checkout, buttons "add to cart", "add to bag", "buy now". True on platform match or ≥2 cart/checkout signals. Stripe Payment Link or SaaS checkout alone is not ecommerce.
- offers_bnpl: Affirm (cdn1.affirm.com, affirm-as-low-as), Klarna (klarnacdn.net, klarna-placement), Afterpay/Clearpay (js.afterpay.com, afterpay-placement), Sezzle (widget.sezzle.com), Zip (static.zip.co), PayPal Pay Later (PayPal SDK with enable-funding=paylater or data-pp-message), Shop Pay Installments (shopify-payment-terms), Bread, Splitit, Uplift. Text "pay in 4", "as low as $", "/mo with", "financing available", links /financing. Script = high; text or /financing = medium. Store bnpl_vendors.
- has_booking_calendar: Calendly (assets.calendly.com, calendly.com/), HubSpot Meetings (meetings.hubspot.com), Chili Piper (js.chilipiper.com), Acuity (acuityscheduling.com), Cal.com, SavvyCal, Microsoft Bookings (outlook.office365.com/book), Google appointment pages (calendar.app.google), Square Appointments, Setmore, Mindbody, Zocdoc, Vagaro, Jane App, OpenTable/Resy. True on vendor script or link.
- has_video_content: iframes from youtube.com/embed, youtube-nocookie.com, player.vimeo.com, fast.wistia.net, play.vidyard.com, loom.com/embed, players.brightcove.net, JW Player; `<video controls>`. Muted autoplay loop without controls does not count.
- has_login: hrefs /login, /signin, /sign-in, /account, /portal, /auth, or subdomains app., my., portal., login., account., dashboard.; `input[type=password]`. Anchors log in, login, sign in, my account, client portal, customer login, member login. True on link match in header/nav. "Join" alone is ambiguous; sign up, join now, create account only when href is a signup path. Store login_url.

### 5.2 Home page link inventory rules

Run against the union of links from every crawled page plus sitemap URLs. Href match = high, anchor-only = medium.

- has_blog: /blog, /insights, /articles, /resources/blog; subdomain blog.; medium.com/@ or *.substack.com owned by the company; anchors blog, insights, articles. `<link rel="alternate" type="application/rss+xml">` = strong. /news alone = medium. Bonus blog_last_post_date from RSS or sitemap lastmod.
- has_podcast: podcasts.apple.com, open.spotify.com/show, /podcast, buzzsprout, transistor.fm, libsyn, simplecast, captivate.fm, podcasters.spotify.com; anchor podcast. Require the show to be the company's (header/footer link or a /podcast page).
- has_knowledge_base: subdomains help., support., kb., docs. (when not API); /help, /support, /knowledge-base, /kb, /help-center; zendesk.com/hc, intercom.help, freshdesk.com/support/solutions, helpscoutdocs.com, document360, gitbook.io; anchors help center, knowledge base, support center, documentation, guides. mailto:support@ is not a KB.
- has_forum: community., forum., forums.; /community, /forum; Discourse (`<meta name="generator" content="Discourse`), Khoros, inSided, Vanilla, Circle.so; anchors community, forum, discussions. Discord (discord.gg, discord.com/invite) and Slack links go to community_channels and do not set has_forum alone.
- has_faq: /faq, /faqs, #faq; anchors faq, frequently asked questions, common questions. JSON-LD FAQPage = high. H2/H3 "FAQ" on the pricing page also counts.
- has_careers_page: /careers, /jobs, /join-us, /work-with-us, /open-positions; boards.greenhouse.io, jobs.lever.co, apply.workable.com, jobs.ashbyhq.com, *.bamboohr.com/careers, *.myworkdayjobs.com, careers.smartrecruiters.com, *.applytojob.com, *.recruitee.com, *.breezy.hr, icims; anchors careers, jobs, we're hiring, join our team, open roles. Store ats_vendor.
- has_newsletter: forms posting to Mailchimp (list-manage.com), Klaviyo (static.klaviyo.com), Substack embed, ConvertKit/Kit, beehiiv, Constant Contact, Omnisend; or form with a single email input plus newsletter, subscribe, stay in the loop, get updates. Email-only footer form = high. HubSpot form (js.hsforms.net) only with newsletter wording.
- has_webinars: /webinar, /webinars, /events/webinars; ON24, zoom.us/webinar/register, register.gotowebinar.com, BigMarker, Livestorm, Goldcast, Demio, Airmeet; anchors webinar, on-demand webinar, virtual event. events alone = low.
- has_youtube_channel: youtube.com/@, /channel/, /c/, /user/; YouTube icon link (aria-label or img alt youtube); Organization JSON-LD sameAs. youtube.com/watch and /embed are video content, not a channel.
- has_mobile_app: apps.apple.com/*/app/, itunes.apple.com/*/app/, play.google.com/store/apps/details?id=; *.app.link, *.onelink.me; anchors download on the app store, get it on google play, download the app; badge alts. `<meta name="apple-itunes-app" content="app-id=…">` or `<meta name="google-play-app">` = high. Store ios_app_id, android_package.
- has_chrome_ext: chromewebstore.google.com/detail/, chrome.google.com/webstore/detail/; anchors add to chrome, chrome extension, browser extension. Also capture Edge (microsoftedge.microsoft.com/addons) and Firefox (addons.mozilla.org) in browser_extensions.
- has_api_docs: developer., developers., api., docs.; /api, /docs/api, /developers, /api-reference, /reference; readme.io, documenter.getpostman.com, stoplight.io, Redoc/Swagger UI; anchors api, api docs, developers, api reference, developer portal. Generic /docs only counts if anchor or linked page mentions API, endpoint, REST, SDK, or authentication.
- has_marketplace: /marketplace, /app-marketplace, /apps, /app-directory, /store (for SaaS); anchors marketplace, app marketplace, app directory, app store. Means the company runs its own marketplace. Links to AWS/Azure/Google Cloud Marketplace, Salesforce AppExchange, Shopify App Store, HubSpot App Marketplace, Atlassian Marketplace go to listed_on_marketplaces.
- has_partners_page: Partners page found by discovery, 200, not soft 404, > 100 words.
- has_integrations_page: Integrations page found; validate ≥ 3 third-party products named.
- has_case_studies: Case Studies page found; validate ≥ 2 story cards or links.
- is_public_company: investors., ir.; /investors, /investor-relations; q4cdn.com, gcs-web.com, sec.gov; anchors investor relations, investors, sec filings, stock information. Text (NYSE: XXX), (NASDAQ: XXX), Nasdaq: XXX, LSE:, TSX: near the company name = high. "A subsidiary of X (NYSE: X)" → parent public; store parent_company, set false.
- does_philanthropy: /giving, /philanthropy, /foundation, /social-impact, /community, pledge1percent.org; anchors giving, philanthropy, foundation, social impact, give back, corporate social responsibility, pledge 1%. /community alone requires anchor match.
- has_esg: /esg, /sustainability, /impact, /corporate-responsibility; PDFs *sustainability*report*, *esg*, *impact-report*; bcorporation.net; anchors esg, sustainability, impact report, corporate responsibility, environmental. B Corp badge = medium (is_b_corp).
- has_dpa: /dpa, /legal/dpa, /data-processing; trust.<domain>, *.safebase.io, app.vanta.com/*/trust, Drata, Whistic; anchors dpa, data processing agreement, data processing addendum.
- has_affiliate_referral_reseller_program: /affiliate, /affiliates, /referral, /refer, /resellers; PartnerStack (*.partnerstack.com), impact.com, ShareASale, Rewardful, FirstPromoter, Tapfiliate, Refersion, ReferralCandy, Friendbuy; anchors affiliate program, affiliates, referral program, refer a friend, reseller, become a reseller. Partners-page text commission, revenue share, referral fee, resell = medium. program_types list of affiliate, referral, reseller.

### 5.3 Home + About: certifications, awards, ownership, reviews

Check visible text plus badge images (img alt, src filename, title).

- Certs: soc 2, soc2, soc 2 type ii, soc 1; iso 27001, iso/iec 27001, iso 27701, iso 9001; hipaa compliant; gdpr compliant, gdpr-ready; ccpa compliant; pci dss, pci compliant; fedramp; hitrust; csa star; stateramp; cyber essentials. Badges: aicpa, soc2, soc-2, iso27001, hipaa, gdpr, pci, fedramp, hitrust. Normalize to SOC1, SOC2, ISO27001, ISO27701, ISO9001, HIPAA, GDPR, CCPA, PCI_DSS, FEDRAMP, HITRUST, CSA_STAR (plus STATERAMP, CYBER_ESSENTIALS). GDPR/CCPA only with a compliance claim. has_soc_2 derived from Certs. Search Home, About, Pricing, Products, and Trust/Security pages.
- Awards: dictionary — inc. 5000, linkedin top startups, deloitte technology fast 500 / fast 50, forbes cloud 100, forbes ai 50, forbes best startup employers, great place to work, best places to work, built in best places, gartner magic quadrant, forrester wave, g2 leader / high performer / momentum leader (badge filenames), fast company most innovative, cb insights ai 100, stevie award. Capture a 4-digit year within 30 characters. "award-winning"/"winner of" go to awards_unmatched.
- is_mbe: minority business enterprise, mbe certified, certified mbe, nmsdc, minority-owned, minority owned business, m/wbe, mwbe; capture dbe, 8(a), hubzone, sdvosb, vosb, veteran-owned into ownership_certs. Explicit claim or badge only.
- is_wosb: women-owned small business, wosb, edwosb, wbenc, wbe certified, certified wbe, women-owned, woman-owned. wosb/edwosb/wbenc = high; "women-owned" alone = medium. Never infer ownership from names, photos, or bios.
- has_reviews: Trustpilot (widget.trustpilot.com), G2, Capterra, TrustRadius, Gartner Peer Insights, Clutch, Yelp, BBB, Elfsight, Trustindex, EmbedSocial, Reviews.io, Yotpo, Judge.me, Okendo, Stamped, Bazaarvoice, PowerReviews, Birdeye, Podium; JSON-LD AggregateRating or Review. Plain quotes → has_testimonials.
- has_g2_reviews: g2.com/products/, images.g2crowd.com, G2 badge/widget. Store g2_url.
- has_google_maps_reviews: g.page/r/, maps.google.com/?cid=, google.com/maps/place/, search.google.com/local/writereview?placeid=; Google review widgets. Recommended external Places lookup.
- g2_category: external from the G2 product page.
- military_discount: military discount, veteran discount, veterans discount, military and first responder, servicemember discount; ID.me, SheerID (services.sheerid.com), GovX (govx.com). Vendor = high; text = medium.

### 5.4 Team page

Board/governance headings raise is_public_company confidence to high when combined with IR signals; alone medium. Awards in leader bios are person-scoped, not company awards. Never use for ownership. Cap provider directories at 50 KB of text.

### 5.5 Products/Services

- has_api: has_api_docs (high) or text rest api, graphql, open api, public api, api access, webhooks, sdk, developer api on Products, Pricing, Integrations (medium).
- has_sso: sso, single sign-on, saml, scim, okta, azure ad, entra id, onelogin as a feature. Ignore "Sign in with Google".
- has_mcp: model context protocol, mcp server(s), mcp integration, remote mcp; /mcp docs links; github.com/<org>/*mcp*. Bare \bmcp\b only within 100 chars of ai, agent, llm, claude, cursor, chatgpt.
- has_claude_plugin: claude within 50 chars of plugin, connector, integration, app, mcp, skill, extension; or anthropic; links to claude.ai or anthropic.com. Home, Products, Integrations only; never Team.
- is_opensource: open source, open-source, self-hosted, community edition, mit license, apache 2.0, agpl, gpl near the product; GitHub star buttons (buttons.github.io, ghbtns.com); github.com/<org>/<repo> links from Products or Home body. Footer GitHub org link alone = false.
- offers_demo: book/request/get/schedule/see a demo, talk to sales; /demo, /request-demo, /book-demo; Chili Piper or Calendly with "demo" slug. watch demo, product tour (Navattic, Storylane, Arcade, Walnut) → has_interactive_demo.
- has_free_trial: free trial, N-day (free) trial, try (it) (for) free, start (your) free trial; "no credit card required" supporting only.
- AI keyword prefilter: ai, artificial intelligence, machine learning, ml, llm, large language model, generative ai, genai, gpt, ai agent, agentic, copilot, nlp, computer vision, neural, predictive model, ai-powered, ai-driven. Zero hits across Home + Products → both AI attributes false without the LLM.

### 5.6 Pricing page

Rendered DOM always. No Pricing page → pricing booleans false except custom_pricing (check Home and Products for quote CTAs); amounts null.

1. Parse plan cards: {plan_name, price_amount, currency, billing_period, unit, is_free, is_custom, raw_text}. Price regex: $, €, £, ¥, usd, eur, gbp, cad, aud then number (or reverse). billing_period: /mo, per month, monthly → month; /yr, per year, annually, billed yearly → year; one-time, lifetime → one_time. unit: per user, per seat, /user, per member, per agent, per location (hour for hourly). Exclude struck-through prices, savings text, add-ons, FAQ amounts.
2. Toggle: extract both monthly and annual states; monthly canonical; annual-only → ÷12 and derived.
3. No plan cards but amounts → LLM with a strict schema; verify every amount string appears in the page.

Attributes: has_pricing_with_amounts (≥ 1 non-zero amount); lowest (min non-zero monthly) and highest (max non-custom monthly) as amount/currency/period/unit, no currency conversion; has_free_subscription (price 0 or free plan, free forever, free tier, freemium, always free, $0/mo; time-unlimited); has_subscriptions (month/year billing, or Recharge, Skio, Loop, Ordergroove, Bold Subscriptions, Smartrr, subscribe & save); has_payg (pay as you go, payg, usage-based, pay per use, metered, only pay for what you use, per 1,000/1k/million requests or tokens, per gb, per minute, credits with per-unit price); custom_pricing (custom, contact us, contact sales, let's talk, talk to sales, get a quote in a plan card; or request a quote, custom pricing, custom quote, pricing available on request). "Starting at $X" counts. Ranges: low end for lowest, high end for highest.

### 5.7 Contact + Offices/Locations

Address extraction: JSON-LD Organization/LocalBusiness PostalAddress (high); microdata/`<address>`/Google Maps embeds; postal parser or US regex (number + street + suffix, city, two-letter state, 5-digit ZIP); store locators (Yext, Brandify, StoreRocket, Storepoint, Stockist, Bullseye, SweetIQ, Uberall; /locations/<city>, /stores/<state>/<city>). Normalize and de-duplicate. Also run on the Home footer.

- has_at_least_one_office: ≥ 1 street address; exclude PO boxes, "mailing address"/"registered agent", virtual mailboxes; coworking counts.
- number_of_locations: unique normalized addresses, or store-locator count; claimed counts ("50+ offices") into claimed_locations_text.
- Store HQ address and phone (keys for Google Maps reviews).

### 5.8 Case Studies/Customers

- has_case_studies: page found and ≥ 2 story cards; also sitemap URLs under /case-studies/ or /customers/.
- industries_of_customers: customer names, logo alts, Industry filter facets (high); combine with Industries page; LLM maps to a fixed taxonomy (~25 industries / NAICS 2-digit); most frequent first.
- company_sizes_of_customers: Enterprise (enterprise, fortune 500/1000, global 2000), Mid-market (mid-market, mid-sized, growing companies), SMB (small business, smb, startups, small teams, solopreneurs, local businesses); plan names on Pricing; LLM decides with hints.

### 5.9 Partners, Integrations, Industries

- Partners: has_partners_page; program text (affiliate, referral, refer, reseller, resell, commission, revenue share, referral fee, channel partner, var; PartnerStack, impact.com, Crossbeam, Impartner, Allbound) → program_types. "Find a partner" directories are not a marketplace.
- Integrations: has_integrations_page with ≥ 3 products; integration_names. Zapier/Make/n8n/webhooks cards imply has_api (medium). MCP/Claude rules run here. Integrations page calling itself a marketplace where third parties list apps → has_marketplace.
- Industries: H2/H3 and sub-nav names (/industries/healthcare) feed industries_of_customers. specialized (draft definition "serves one vertical"): true when the Industries page lists exactly one industry or ≥ 70% of case studies are in one industry.

### 5.10 LLM classification pass

One call per site after rules. Never overrides a high-confidence code or link result. Input ≤ 12k tokens (target ~3,000): Home, About, Products (≤ 5), Pricing, Industries markdown, first 20 case-study titles, plus a JSON block of rule signals.

| Attribute | Definition | Output |
|---|---|---|
| business_model | Who pays. B2B, B2C, or B2B2C | enum + also_serves list |
| is_saas | Primary offering is internet software on a recurring subscription | bool |
| is_retail | Sells physical consumer goods directly to consumers, online or in stores | bool |
| is_ai_native | Core product is AI | bool |
| is_ai_enabled | Product feature materially uses AI/ML; true when AI-native | bool |
| company_sizes_of_customers | See 5.8 | list |
| industries_of_customers | Fixed taxonomy | list |
| specialized | Pending definition | — |

Each attribute output: {value, confidence, evidence_quotes[]}. Every quote must be a verbatim substring of the input (after whitespace normalization); otherwise confidence low. Temperature 0, JSON-schema output. Skip the call when rules settle every LLM attribute. Small fast model; batch API preferred.

## 6. Master attribute table

has_blog, B2B/B2C/B2B2C, is_retail, is_ai_native, is_ai_enabled, has_free_trial, has_free_subscription, has_subscriptions, PAYG, has_pricing_with_amounts, lowest_pricing_amount, highest_pricing_amount, custom_pricing, has_ecommerce, is_opensource, is_saas, offers_demo, has_mobile_app, has_chrome_ext, has_reviews, has_google_maps_reviews, has_g2_reviews, has_api, has_sso, has_partners_page, has_integrations_page, has_blog (dup), has_podcast, has_knowledge_base, has_chat, has_affiliate_referral_reseller_program, has_forum, has_esg, has_soc_2, has_at_least_one_office, is_public_company, g2_category, Certs, Awards, Specialized, number_of_locations, has_case_studies, industries_of_customers, company_sizes_of_customers, has_faq, has_careers_page, has_js_rendering, has_cloudflare, has_antibot_software, has_api_docs, has_marketplace, has_mcp, has_claude_plugin, does_philanthropy, is_parked_domain, has_login, offers_bnpl, military_discount, is_Minority Business Enterprise, is_Women-Owned Small Business, has_video_content, has_booking_calendar, has_newsletter, has_webinars, has military discount (dup), has_dpa, has_cookie_consent_mechanism, has_youtube_channel.

## 7. Issues and open questions

- Duplicates merged: has_blog and military_discount. 66 unique attributes.
- specialized has no definition; this build uses the draft "serves one vertical".
- has_soc_2 derived from Certs.
- Renamed to snake_case: business_model, has_payg, is_mbe, is_wosb.
- Recommended 12th page type Trust/Security/Legal (security, trust, compliance, legal, privacy, dpa).
- External lookups (g2_category, has_google_maps_reviews, SEC, SBA/SAM.gov) are outside the site crawl.
- Open definitions: has_forum (Discord/Slack?), has_marketplace (own vs listed), has_reviews (third-party only), is_retail (online-only counts), specialized.
- Run all crawls from one fixed US region.
- Raw HTML retention policy undecided.
