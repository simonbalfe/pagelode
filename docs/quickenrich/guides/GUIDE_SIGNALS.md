# Signals

How `internal/detect` turns a stored crawl into one row per site, and how each of the 66 attributes in `internal/detect/attributes.go` is detected. Pipeline around it: [GUIDE_PIPELINE](GUIDE_PIPELINE.md). Accuracy lives in the dashboard ([dashboard](GUIDE_DASHBOARD.md)), not here.

## How values are decided

### Order of work

Rules first, the LLM only where they can't decide: [0008](../decisions/0008-rules-first-then-llm.md).

1. `Detectors` in `internal/detect/registry.go`, in order.
2. LLM pass (`internal/llm`, only with `--llm`). Its last step can override the booking, testimonial, subscription, price, cert and customer name rule values ([GUIDE_PIPELINE](GUIDE_PIPELINE.md#snippet-decisions)).
3. `derive` in `internal/detect/registry.go` (`is_saas`, `website_gaps`, `support_channels`, `is_ai_enabled`).
4. `assemble` in `internal/detect/assemble.go`: fills unset values and writes evidence.

Detection reads only the crawl directory, so rules and prompts re-run without re-crawling.

### Precedence

`Findings.Set` in `internal/detect/findings.go`. Method rank: code (6), link (5), text (4), llm (3), external (2), derived (1).

- A `high` value is never replaced by a lower-ranked method.
- Otherwise higher confidence wins, then higher method rank, then `true` over `false`.
- A losing list finding adds its evidence only; values are not merged.
- The LLM classification skips attributes that already have a `high` finding. The snippet decisions step uses `Findings.Replace`, so a verified answer replaces the rule value for `has_booking_calendar`, `has_testimonials`, `has_subscriptions`, the prices, `certs` and `customer_names`, except for proofs it cannot see (scripts, widget vendors, subscription apps).

### True, false and null

Detectors write only `true` or values (phase 1 flags and the AI prefilter also write `false`). `assemble` fills the rest:

- Bool: `false` if a required page type was fetched with 2xx, else `null`.
- List: `[]` on the same rule, else `null`.
- Text, Number, Int: `null`.
- `Findings.Unknown` forces `null` with a `null_reason`.

`requiredPages` in `internal/detect/assemble.go` lists the pages that make `false` valid. Unlisted attributes need only `home`, which is almost always fetched, so misses usually show as `false`.

| Attribute | Pages (any one fetched) |
|---|---|
| `has_subscriptions` | pricing, home |
| `has_free_trial` | home, products, pricing |
| `has_mcp` | home, products, integrations |
| `is_ai_native`, `is_ai_enabled` | home, products |
| `certs` | home, about, pricing, products, trust |
| `awards`, `ownership_certs` | home, about |
| everything else | home |

### Evidence

Why every value names its rule: [0009](../decisions/0009-rule-tagged-evidence.md).

One row per attribute with a finding: confidence (`high`, `medium`, `low`), method, and up to 5 to 10 proofs. Values filled by `assemble` as `false` or `[]` get no row. A true value always has at least one proof.

| Proof field | Meaning |
|---|---|
| `rule` | `<topic>.<rule>`, one per detection branch, for example `case_studies.story_links`. Link rules use `<rule name>.<subdomain\|path\|url\|anchor>` |
| `matched` | Exact trigger (keyword, path, URL, regex, signature, header, nameserver, JSON-LD type), max 120 chars |
| `url` | Link target, or the page or file holding the text or code |
| `snippet` | Anchor or surrounding text, max 300 chars |
| `source_url` | Links: the page or sitemap the link was on, if not `url` |
| `source_page_type` | Page type the proof was found on |
| `region` | Links: `header`, `nav`, `footer`, `body`, `sitemap` |

A `null` value gets a row with no proofs and a `null_reason`. Text, Number and Int attributes that are simply not found are `null` with no row.

| `null_reason` | When |
|---|---|
| `required_page_not_fetched` | No `requiredPages` page was fetched |
| `site_timeout` | Same, because `PAGELODE_SITE_TIMEOUT` cut the site |
| `triage_undetermined` | A phase 1 flag was not set |
| `pricing_page_not_fetched`, `integrations_page_not_fetched`, `case_studies_page_not_fetched` | The selected page failed to fetch |
| `llm_not_run`, `llm_error` | No `--llm`, or the call failed |
| `dns_not_checked` | DNS email attribute without `mail_dns` (old crawl, or the MX/TXT/`_dmarc` lookup failed) |
| `no_nameservers` | `dns_provider` with no nameservers saved |
| `registration_not_found` | `domain_age` without `registration` (RDAP and Wayback both failed, lookups off, or the site was not live) |
| `ad_library_not_checked` | `ad_library_ads` with no `ad_libraries` (no Meta tag on the home page, lookups off, or the site was not live) |
| `ad_library_failed` | `ad_library_ads` when the ad library search failed after its retries |

### Shared inputs

- Page text (`pageText`, `internal/detect/text.go`): markdown, lowercased, whitespace collapsed, cookie-banner lines and embedded privacy or cookie policy sections dropped.
- Code corpus (`codeCorpus`, `internal/detect/cache.go`): HTML tags and attributes, inline script and style, raw plain-HTTP HTML for rendered pages, third-party `script[src]` and `iframe[src]` hosts.
- Links: all saved page and sitemap links. `high` for an href match (own path or subdomain, vendor URL), `medium` for anchor text of 6 words or fewer, never for `mailto:` or contact links (`linkRule.match`, `internal/detect/linkrule.go`).
- Hosted-platform sites (`hostedPlatforms`, `internal/links/normalize.go`): on `substack.com`, `wordpress.com`, `wixsite.com`, `weebly.com`, `squarespace.com`, `webflow.io`, `jimdofree.com`, `godaddysites.com`, `carrd.co`, `notion.site`, `google.com` (Google Sites), `itch.io`, `zenfolio.com`, `ueniweb.com`, `glossgenius.com` the subdomain is the company domain, so platform links are excluded (`scopeHostedLinks`, `internal/detect/domains.go`).
- Link-inventory signals (`newInventory`, `internal/detect/inventory.go`) ignore links found on pages outside the company domain, such as a platform's own terms or privacy page reached from a hosted site. A link from such a page that points back to the company domain still counts, for example a sister brand's page linking to the company's academy subdomain.
- Wappalyzer (`internal/detect/technologies.go`, `wappalyzergo`): fingerprints on headers, cookie names and HTML. An input, never a column. Feeds `has_chat` ("Live chat"), `has_booking_calendar` ("Appointment scheduling"), `has_newsletter` (category "Email"), `is_shopify`, `is_woocommerce`, `ad_pixels`; rule `technologies.wappalyzer`.
- `PAGELODE_LINKS=relevant` stores only links accepted by `RelevantLink` (`internal/detect/relevant.go`); a new link rule must be added there or it gets no input in that mode.

### Cross-cutting failure modes

- Script-only widgets are missed on pages kept as plain HTML. `fetchPage` (`internal/crawl/page.go`) keeps plain HTML for non-pricing pages with 100 or more words, so injected scripts are absent from the code corpus. `has_chat`, `has_booking_calendar`, `has_newsletter` and `ad_pixels` then read `false`.
- `PAGELODE_RENDER=never` renders only for an empty mount node, noscript warning, challenge or under 100 words on home, and under 30 words elsewhere. Pricing toggles are never clicked and `has_js_rendering` is `null`.
- Short anchors and broad paths over-match: `/impact` sets `has_esg` (the bare anchor "environmental" no longer does, since product links such as "Environmental Noise Levels" matched), `/account` sets `has_login`, "entrar" and "anmelden" also match signup or event links.

## Attributes

Each entry: meaning, how it is detected, how it fails. Confidence is given where it varies.

### Crawlability

Set in phase 1 on the home page (`internal/crawl/triage.go`, `home_fetches.go`, `js_rendering.go`, `redirect.go`, `parked.go`, `placeholder.go`, `cloudflare.go`, `antibot.go`, `challenge.go`; `internal/detect/crawlability.go`). Method code.

- `is_live` (bool): the site answers with a real page. High; medium for an unrelated redirect.
  - `false` on: DNS NXDOMAIN; no response on any `https/http` plus `www` variant; parked; redirect to an unrelated site; placeholder page (default nginx, Apache, IIS, cPanel, Plesk, LiteSpeed, `Index of /`, coming soon, under construction); status outside 2xx without a challenge; non-HTML home; home under 50 words.
  - Bot-blocked sites are `null`.
- `final_domain` (text): final host without `www.`. High.
- `is_parked_domain` (bool): high.
  - Hosts in the redirect chain or final URL: `sedoparking.com`, `parkingcrew.net`, `bodis.com`, `above.com`, `dan.com`, `afternic.com`, `hugedomains.com`, `godaddy.com/domainsearch`, `forsale.godaddy.com`, `undeveloped.com`, and the domain marketplaces `expireddomains.com`, `sedo.com`, `buydomains.com`, `domainmarket.com`, `brandbucket.com`, `squadhelp.com`.
  - Nameservers containing `sedoparking`, `bodis`, `parkingcrew`, `above.com`.
  - Text "this domain is for sale", "buy this domain", "domain may be for sale"; "related searches" and "sponsored listings" only on pages under 1,000 words.

Debug flags live on the `sites` row only, with evidence in `phase1_evidence`, never in `crawled_company_attributes`:

| Flag | Rule |
|---|---|
| `redirect_type` | `other_domain` if the registered domain changed; `same_domain_path` if the host changed apart from `www.` or the final URL has a path; `none` if same host over https; else `same_site` |
| `parked_vendor` | Parking host or nameserver vendor |
| `has_js_rendering` | Render triggers: under 300 words, empty mount node, noscript JS warning, bot challenge. `true` if plain words are under 30% of rendered, or plain under 100 and rendered over 300. `null` for non-HTML home, dead status, failed render, challenge, or `PAGELODE_RENDER=never` |
| `has_cloudflare` | Nameserver `ns.cloudflare.com`; headers `server: cloudflare`, `cf-ray`, `cf-cache-status`; cookies `__cf_bm`, `cf_clearance`, `__cflb`; `/cdn-cgi/` (medium alone) |
| `has_antibot_software`, `antibot_vendor` | Challenge or vendor markers below; if home shows none, the same checks run on every crawled page |

- `internal/fetch/signatures.json`: the one list of vendor markers (`anti_bot`, `vendor_hints`, `challenge.titles`, `challenge.headers`), read by Go (`internal/fetch/signatures.go`) and by `browser-service/src/render/challenge.ts`. `internal/crawl/antibot.go` iterates it for evidence, so fetch vendor attribution and crawl evidence agree.
- `internal/fetch/signatures.json` matching: header and cookie names are case-insensitive, exact or prefix; a header may also require a value substring; HTML markers and challenge titles are substring matches.
- `internal/fetch/signatures.json` vendor names are canonical (`aws_waf`, not `aws-waf`).
- `vendor_hints` (Cloudflare `cf-ray`, `__cf_bm`, `cf_clearance`) only attribute a vendor to a blocked response in fetch; they never set `has_antibot_software`.

| Anti-bot vendor | Headers | Cookies | HTML or other |
|---|---|---|---|
| Cloudflare | `cf-mitigated: challenge` | | `/cdn-cgi/challenge-platform/` |
| Turnstile | | | `challenges.cloudflare.com/turnstile`, `cf-turnstile` |
| Akamai | `akamai-grn` | `_abck`, `bm_sz`, `ak_bmsc` | |
| PerimeterX | | `_px*` | `px-captcha`, `client.perimeterx.net` |
| DataDome | `x-datadome`, `x-dd-b` | `datadome` | `captcha-delivery.com` |
| Imperva | `x-iinfo` | `incap_ses_*`, `visid_incap_*`, `reese84` | |
| Kasada | `x-kpsdk-*` | | |
| AWS WAF | `x-amzn-waf-*` | `aws-waf-token` | `aws-waf-token` in HTML |
| Sucuri | `x-sucuri-id`, `x-sucuri-block`, `server: sucuri/cloudproxy` | | |

- `internal/fetch/signatures.json` `challenge.titles`: a page title containing any entry is a challenge title: `just a moment`, `one moment`, `attention required`, `security verification`, `checking your browser`, `making sure you're not a bot`, `bot verification`, `verify you are human`, `are you a robot`, `security check`, `ddos-guard`, `one more step`, `please wait`. Matched as a substring in both Go and the browser settle loop.
- `internal/fetch/classify.go` noscript JavaScript warning: one phrase list (`enable javascript`, `javascript is required or disabled`, `requires javascript`, `needs javascript`, `turn on javascript`, `javascript to run, view or use`, `activate javascript`, `javascript must be enabled`, `without javascript`), shared with `internal/crawl/page_markup.go` for the render trigger.
- `internal/crawl/challenge.go` status sets differ on purpose: 403, 429, 503 gate challenge-body checks; 403, 406, 429, 503 gate WAF block text (AWS WAF "request blocked" only 403); `internal/fetch/classify.go` also treats 401 and 520-530 as blocked HTML because it only decides whether to retry or render.

Also counted: Turnstile in HTML, captcha interstitials, WAF block pages (status 403, 406, 429 or 503 plus vendor block text; AWS WAF "request blocked" only on 403).

### Site widgets

`internal/detect/widgets.go` (chat, shared `detectVendorWidget`), `widgets_booking.go`, `widgets_login.go`, `widgets_ads.go`, `widgets_gaps.go`, `widgets_support.go`.

- `has_chat` (bool, code, high): chat vendor script on any page.
  - `widget.intercom.io`, `js.intercomcdn.com`, `js.driftt.com`, `js.usemessages.com`, `static.zdassets.com/ekr/snippet.js`, `cdn.livechatinc.com`, `embed.tawk.to`, `client.crisp.chat`, `code.tidio.co`, `wchat.freshchat.com`, `js.qualified.com`, `static.olark.com`, `config.gorgias.chat`, `static.ada.support`, `liveperson.net`, `lpsnmedia.net`, `embeddedservice`, `embedded_svc`, `chat-assets.frontapp.com`, `code.jivosite.com`, `smartsuppchat.com`, `call.chatra.io`, `widget.helpcrunch.com`, `chatbase.co/embed.min.js`, `cdn.botpress.cloud`, `cdn.landbot.io`, `widget.kommunicate.io`, `public.palmate.ai`, `aitwin.vercel.app/widget-frame`, Shopify `storefront/web-components/chat.js`, Userlike, Pure Chat, SnapEngage, Zopim, Comm100, Trengo, Chatwoot, Re:amaze, Gist, Podium, LiveAgent, Brevo Conversations, Kustomer, Gladly, LeadConnector, TalkFurther, Roof AI, RentCafe chat, Joinf, GeekyBot; Gorgias `gorgias-loaded`; Zoho SalesIQ needs `widgetcode`, `zsiqscript` or `salesiq.zoho`; Wappalyzer "Live chat".
  - A site's own chat script counts by file name (`chat-widget.js`, `*chatbot*.js`, `*webchat*.js`, `*livechat*.js`, `*chat-popup*.js`); a stylesheet alone (`livechat.css`) does not.
  - WhatsApp chat plugins (chaty, wp-whatsapp-chat, click-to-chat-for-whatsapp, wp-whatsapp, Joinchat, `ht_ctc_chat_var`, `njt_wa`) count as chat.
  - Any `chat-widget.js` and any `.js` or `.css` file named like chatbot, webchat, livechat or chat_popup; names starting `disable-`, `hide-` or `remove-` are skipped.
  - Text inside `<link rel=preconnect|dns-prefetch>` and `<meta http-equiv=Content-Security-Policy>` is ignored, since hints and CSP host lists do not load a widget.
  - Fails: widgets injected by a tag manager or after load are invisible on non-rendered pages.
- `has_booking_calendar` (bool, code or link): high for scripts and links, medium for link text.
  - Scripts or links on any page: `assets.calendly.com`, `calendly.com/`, `meetings.hubspot.com`, `chilipiper.com`, `acuityscheduling.com`, `cal.com/`, `savvycal.com`, `outlook.office(365).com/book`, `calendar.app.google`, Square appointments, `setmore.com`, `mindbodyonline.com`, `zocdoc.com`, `vagaro.com`, `janeapp.com`, `opentable.com`, `resy.com`; Wappalyzer "Appointment scheduling".
  - LLM decision (only with `--llm`): decides from booking-word links and lines whether a visitor can book online; it can add `true` and clear a link or anchor `true`.
  - Link text (rule `booking.anchor`, medium, 6 words max): book or schedule a call, consultation, appointment or meeting, plus German, French, Spanish, Portuguese, Italian, Dutch, Swedish and Polish equivalents (`termin buchen`, `prendre rendez-vous`, `reservar cita`, `reservar agora`, `afspraak maken`, `boka tid`).
  - Also reservation and booking text: book now, book online, book a table, book your stay, book a room, book appointment, book a consult, session, lesson, tour or tasting, schedule online, online booking or reservation, reserve a table, make a reservation or appointment, and German, Dutch, French, Spanish, Italian, Czech, Norwegian, Swedish, Danish, Polish, Portuguese and Turkish forms (`jetzt buchen`, `boek nu`, `reserveer`, `réserver en ligne`, `prenez rendez-vous`, `reserva online`, `prenota online`, `rezervace`, `bestill bord`, `boka bord`, `zarezerwuj`, `randevu al`).
  - Also booking engines as scripts or links: Fresha, Treatwell, Booksy, Salonized, Doctolib, SimplyBook, TidyCal, YouCanBookMe, NexHealth, WellnessLiving appointments, SynXis, SiteMinder (`book-directonline.com`, `direct-book.com`), Simple Booking, Cloudbeds, TheFork widget, SevenRooms, Tock, Quandoo, Zenchef, FareHarbor, Checkfront, Bookeo, Pitchup, Phorest, Timely.
  - Fails: `tel:` and `mailto:` links, and own links to a contact page (`/contact`, `/contact-us`, `/contacto`, `/kontakt` and similar), never count: they are a call or a contact form. "Request an appointment", `termin vereinbaren` and `pedir cita` are dropped: they ask for a callback.
- `has_login` (bool, link or code): where a customer signs in.
  - High: header or nav link to a login path or subdomain, or `input[type=password]` on any page.
  - Medium: header anchors, signup links to own signup paths, footer anchors, body-menu anchors repeated on 2 or more pages, login paths or subdomains in any other non-sitemap link.
  - Paths: `/login`, `/log-in`, `/signin`, `/sign-in`, `/account`, `/my-account`, `/portal`, `/auth`, `/accedi`, `/anmelden`, `/connexion`, `/inloggen`, `/min-side`, `/minside`, `/mein-konto`, `/mi-cuenta`, `/mon-compte`, `/mijn-account`, `/moje-konto`, `/logga-in`, `/logg-inn`, `/kirjaudu`, `/giris`. Subdomains: `app.`, `my.`, `portal.`, `login.`, `account.`, `dashboard.`.
  - Anchors: log in, sign in, my account, client or customer portal, member login, plus phrases in 12 languages (`accedi`, `anmelden`, `se connecter`, `iniciar sesión`, `inloggen`, `войти`, `ログイン`, `mon compte`, `mein konto`, `mi cuenta`, `minha conta`, `area clienti`, `mijn account`, `logga in`, `moje konto`), including `giriş` (Turkish, Azerbaijani), `min side` (Norwegian, Danish), `logg inn`, `log ind`, `kirjaudu`, `mon espace`, `přihlásit se`, `σύνδεση`, `登录`, `로그인`.
  - Login buttons (`login.button`, medium, code): a `button`, `[role=button]`, `input[type=submit|button]` or `<a>` with an empty, `#` or `javascript:` href whose text is 4 words or fewer and matches a login anchor, inside a `header`, `nav`, `footer`, banner or navigation role, or under an element whose id or class contains `header`, `navbar`, `topbar` or `menu`. Real hrefs are covered by the link rules above, so body buttons and article anchors never count.
  - Sitemap-only URLs never count: a WooCommerce `/my-account` page that no visitor is shown is not a login. The audit judge question says the same.
  - Signup anchors ("sign up", "join now", "create account") count only toward own `/signup`, `/sign-up`, `/register`, `/join`, `/create-account`, `/registration`.
  - Fails: `/account` and generic anchors match shop account pages and event signups.
- `ad_pixels` (list, code, high): values `google_ads`, `meta`, `linkedin`, each with a proof (rule `ad_pixels.tag_code` or `technologies.wappalyzer`). `[]` means none found.
  - `google_ads`: `AW-` plus 6 or more digits, `googleadservices.com/pagead/conversion`, `googleads.g.doubleclick.net/pagead/viewthroughconversion`. A bare `G-…` id does not count.
  - `meta`: `connect.facebook.net/…/fbevents.js`, `fbq('init'`, `facebook.com/tr?id=`. The Facebook SDK (`sdk.js`, like or share) does not count.
- `ad_library_ads` (list, code, high): ad libraries showing a live ad that links to the company's own domain. Value `meta`, each with a proof per ad (rule `ad_library_ads.meta_active`, url the ad's library page, matched the ad's link). `[]` means searched with no matching ad. From the site row `ad_libraries` {library, query, url, checked_at, results, ads, error}. `internal/crawl/ad_library.go` (`lookupAdLibrary`), `internal/fetch/ad_library.go` (`AdLibrary.ActiveAds`), `internal/detect/widgets_ads.go`.
  - Gate: only live sites whose home page HTML has the Meta tag (the `ad_pixels` `meta` patterns), so the paid proxy traffic goes only to sites that advertise.
  - Search: the Meta ad library keyword search for the registered final domain, active ads, all countries, first page (up to 30, Meta returns about 10). A plain HTTP session with a Chrome TLS fingerprint through `PAGELODE_AD_LIBRARY_PROXY`; Meta rate-limits direct requests. Sessions are reused; a failed call retries up to 3 times on a new session.
  - Match: an ad counts only when its link or caption host is the domain or a subdomain (`LibraryAd.LinkTo`); `l.facebook.com` redirects are unwrapped. Other companies' ads that only mention the domain are dropped. Up to 5 matching ads are kept.
  - Fails: ads that send people to a lead form, app store or another domain are missed; a tag loaded only through a tag manager is not seen, so the site is not searched.
  - Google and LinkedIn ad libraries are not searched yet.
  - `linkedin`: `snap.licdn.com/li.lms-analytics/insight…`, `_linkedin_partner_id`, `px.ads.linkedin.com/collect`. Wappalyzer "Linkedin Ads" is unused because it matches CSP headers.
  - Fails: pixels loaded only through a tag manager are invisible unless rendered, so `[]` is weak evidence.
- `website_gaps` (list, derived, medium): what the site lacks. `null` without a home page, `[]` for no gap. Rule `website_gaps.<value>` (`deriveWebsiteGaps`).
  - `no_booking`, `no_chat`: `has_booking_calendar` or `has_chat` is not true. Weaker than the others, since tag-manager widgets look missing.
  - `no_contact_form`: no `<form>` with a `<textarea>` and no form vendor on contact or home (HubSpot forms, Typeform, Jotform, Formstack, WPForms, Contact Form 7, Gravity Forms, Cognito, Tally, Ninja Forms, Fluent Forms, Zoho Forms, Wufoo, 123FormBuilder, Paperform, Formspree, Getform, Google Forms). A single-email newsletter form does not count.
  - `no_mobile_viewport`: no `<meta name="viewport">` on home.
  - `no_https`: final URL is not https.
- `support_channels` (list, link or derived): values `phone`, `email`, `chat`, `ticket`, each with a proof. `[]` when home was fetched and nothing matched. Social profiles are not a value.
  - `phone`: `tel:` link (`support_channels.tel_link`), a found `hq_phone` (`support_channels.hq_phone`, medium), or a number written on contact, home, about or offices pages (`support_channels.phone_text`, medium). Written numbers come from three shapes in the body text: a label (`tel`, `tlf`, `phone`, `mobil`, `mobile`, `office`, `reception`, `hotline`, `call`, `appelez`, `ring`, `puh` and similar), an international `+` or bracketed or `ddd-ddd-dddd` shape, or a national grouped shape (`06 20 84 93 47`, `38 70 16 16`, `0478 879 706`). Every candidate must parse as a valid, non-premium, non-repeating number in a region taken from the domain TLD, JSON-LD address country or page language. Text before the number naming a fax, VAT, registration, company, ABN, SIRET, IBAN or similar id rejects it.
  - `email`: `mailto:` link (`support_channels.mailto_link`), a Cloudflare email-protection link (`support_channels.cloudflare_email_link`, high, matched is the href) or `data-cfemail` attribute (`support_channels.cloudflare_email`, medium, matched is the hex), or an address written on contact, home, about or offices pages (`support_channels.email_text`, medium). Cloudflare values are decoded (first hex byte is the XOR key for the rest) and count only when the result is an email address. Image file names and `example.`, Sentry and Wix system addresses are skipped.
  - `chat`: `has_chat` true (`support_channels.chat_widget`, same confidence as the chat finding).
  - `ticket`: links to `/requests/new`, `/tickets/new`, `submit-a-ticket`, `submit-a-request`, Zendesk, Freshdesk, Zoho Desk, Jira Service Management, HappyFox, Kayako (`support_ticket.url`, high); link text such as "submit a ticket" or "open a support ticket" (`support_ticket.anchor`, medium).

### Content and community

`internal/detect/inventory.go` (dispatch), `content_*.go`, `corporate_careers.go`, `trust_esg.go`, `trust_dpa.go`. Link rules read the full link table (crawled pages plus sitemap).

- `has_blog` (bool, link or code): high for hrefs and RSS, medium for anchors and `/news`.
  - Paths `/blog`, `/blogs`, `/insights`, `/articles`, `/resources/blog`; subdomain `blog.`; anchors blog, insights, articles; `/news` is medium. `medium.com/@` and `*.substack.com` count only in header, nav or footer.
  - RSS or Atom `<link rel=alternate>` is high only if the home feed has 2 or more dated items or a blog link sits in header, nav or footer.
  - Fails: comment feeds (`/comments/feed`, `/feed/comments`) and shop feeds (`/collections/…`, `/products…`) never count; a bare WordPress `/feed/` is not a blog.
  - Fails: a feed holding theme demo posts ("Hello world!", "Post 1 Headline", "Sample post", "Blog Post Title", "Lorem ipsum") never counts. A blog root listed only in the sitemap counts only when the site has post URLs (see `blog_last_post_date`); an empty /blog page is not a blog.
- `blog_last_post_date` (text, `YYYY-MM-DD`, code): only when `has_blog` is true, from feed and sitemap data since blog pages are not fetched. `null` if no date.
  - Feed item `pubDate`, `published` or `date` (`blog.feed_post_date`, high); `updated` only without a publish date.
  - Sitemap `lastmod` on post URLs (`blog.sitemap_lastmod`, medium). A post URL is a page under a blog root (`/blog`, `/blogs/<handle>`, `/news`, `/insights`, `/articles`, `/posts`, `/journal`, `/blog-...`), a `/YYYY/MM/<slug>` path, a page on the `blog.` subdomain, or any page listed in a sitemap file named like `post`, `blog`, `news` or `article`.
  - Fails: the blog root itself (`/blog`, `/blogs/news`) and category, tag, author and page archives are never posts; a lastmod shared by 3 or more posts and by over half of the dated posts is a bulk re-stamp and is skipped.
  - Fails: `lastmod` is an edit date, so edited old posts read as new. A date shared by more than half of 3 or more post URLs (bulk stamp) is skipped.
- `has_knowledge_base` (bool, link): high for hrefs, medium for anchors and docs.
  - Subdomains `help.`, `support.`, `kb.`; paths `/help`, `/knowledge-base`, `/kb`, `/help-center`; hosts `zendesk.com/hc`, `intercom.help`, `freshdesk.com/support/solutions`, `helpscoutdocs.com`, `document360`, `gitbook.io`; anchors help center, knowledge base, support center.
  - Page text (medium, `knowledge_base.text`): browse, search, visit, check, read, access, see or explore "our" or "the" knowledge base, help center, help docs or support articles.
  - `/support` (medium) only if the anchor or linked page title or h1 reads like help, FAQ, guides, tutorials or how-to.
  - Also paths `/helpcenter`, `/help-centre`, `/knowledgebase`, `/hilfe`, `/aide`, `/ayuda`, `/ajuda`, `/aiuto`, `/hjelp`, `/hjalp`, `/documentation`, and anchors documentation, Hilfe-Center, Wissensdatenbank, centre d'aide, base de connaissances, centro de ayuda, base de conocimiento, centro de ajuda, base de conhecimento, centro assistenza, helpcentrum, kennisbank, hjälpcenter, kunskapsbas, hjelpesenter, pomoc, yardım merkezi. Links whose path or anchor names legal, privacy, cookie, accessibility or `avis` pages are skipped. FAQ pages are not a knowledge base: the spec keeps `has_faq` separate.
  - Fails: files under `/docs` (`.pdf`, `.doc`, `.xls`, `.ppt`, `.zip`, `.txt`, `.csv`) are downloads, not documentation.
  - Anchors count only on own links, and only when the phrase leads the anchor ("Help Center", "Visit our Help Center"); "Autism Support Centre" and a "Help Centre" link to another company's site do not. Ticket forms (`/requests/new`, `/tickets/new`) are not a knowledge base. Page text on privacy, policy, terms, legal and cookie pages is skipped.
  - `docs.` subdomain is a knowledge base if it reads like help and has no API terms, else API docs. `/docs` is a knowledge base unless the anchor or linked page mentions api, endpoint, rest, sdk, authentication.
- `has_careers_page` (bool) and `ats_vendor` (text): link or code, high for hrefs and ATS, medium for anchors. The crawl fetches one `careers` page, because ATS links (Ashby, Greenhouse, Lever) usually sit only there.
  - Paths `/careers`, `/jobs`, `/join-us`, `/work-with-us`, `/open-positions`; anchors careers, jobs, we're hiring, join our team, open roles; equivalents in German, French, Spanish, Portuguese, Italian, Dutch, Swedish and Polish (`karriere`, `emplois`, `carreiras`, `vacatures`).
  - Also subdomains `careers.`, `jobs.`, `karriere.`, `karjera.`; paths `/career`, `/vacancies`, `/employment`, `/job-openings`, `/job-opportunities`, `/employment-opportunities`, `/kariyer`, `/karir`, `/ledige-stillinger`, `/stellen`, `/empleos`, `/offres-d-emploi`, `/carriere`; anchors vacancies, job openings, job or employment or career opportunities, employment, work with us, now hiring, current openings, open positions, and Czech, Lithuanian, Indonesian, Norwegian, Spanish, French, German, Turkish, Finnish and Polish forms. Anchors naming law, attorneys, solicitors, discrimination, claims, tribunals, rights, agencies, insurance, visas, services or screening are denied ("Employment Law").
  - ATS vendors (links and code, first match wins): Greenhouse, Lever, Workable, Ashby, BambooHR, Workday (`myworkdayjobs.com`), SmartRecruiters, JazzHR (`applytojob.com`), Recruitee, Breezy, iCIMS. Also (1i3): Teamtailor, Personio, Homerun, JOIN, Jobvite, Taleo, SuccessFactors, Zoho Recruit, Pinpoint, Comeet, Rippling, Freshteam, ADP, Paycom, Paylocity, UKG (UltiPro), Dayforce, Avature, Workstream, ApplicantPro, Jobsoid, isolved, TriNet, Recruiterflow, HiringThing, AppliTrack, CivicPlus HRMS, TED K12, softgarden, d.vinci, rexx, concludis, DigitalRecruiters, Factorial, PeopleForce, Keka, Avionté, TempWorks, Indeed hosted pages, and the WordPress plugins WP Job Manager and WP Job Openings; BambooHR also by its `/js/embed` script.
- `has_newsletter` (bool, code): high or medium.
  - High: an email-input form whose HTML names a vendor (Mailchimp, Klaviyo, Substack, ConvertKit/Kit, beehiiv, Constant Contact, Omnisend, Brevo/Sendinblue, MailerLite, The Newsletter Plugin, MailPoet, Mad Mimi, AWeber, GetResponse, Campaign Monitor, EmailOctopus, Acumbamail, Flodesk, Moosend); a vendor embed outside `<style>` (`mc_embed_signup`, `mc4wp-form`, `klaviyo-form-<id>`, `sib-form-container`, `ml-form-embed`, `mailpoet_form`, `tnp-subscription`); a footer form with exactly one email field and no other visible field; a `substack.com/embed` iframe; `static.klaviyo.com` plus an email form; Wappalyzer "Email" plus an email form.
  - High links (`newsletter.signup_path`, `newsletter.signup_host`): an own link whose last path segment is a newsletter signup page (`newsletter`, `newsletter-signup`, `join-our-mailing-list`, `email-updates-signup`, `nieuwsbrief`, `infolettre`); a link to `eepurl.com`, `list-manage.com/subscribe` or `mailchi.mp`. Archive, tag, category and `/newsletters` pages and PDFs are skipped.
  - Medium (`newsletter.subscribe_action`): an email form with no textarea or password whose `action` contains subscribe, newsletter, mailing list or opt-in.
  - Medium, all needing signup wording or markup: a form with one email field, at most 2 other visible fields, no textarea and no password, with wording within 3 ancestors under 600 characters or a newsletter or subscribe class, id or name (`newsletter.form_marker`); an email input outside a form, or inside an ASP.NET page-wide form (`__VIEWSTATE`), with wording in its nearest 3 ancestors; `js.hsforms.net` plus wording on the page.
  - Medium (`newsletter.signup_anchor`): an own link of up to 6 words reading newsletter, newsletter signup, join our mailing list, email updates or similar, not archive, past, issue, edition or a year.
  - Wording: newsletter(s), subscribe, unsubscribe, by subscribing, stay in the loop, get updates, mailing list, email updates, email list, your inbox, plus equivalents in German, French, Spanish, Italian, Portuguese, Dutch, Russian, Polish, Czech and Japanese.
- `has_youtube_channel` (bool, link or code): high for links or any JSON-LD `sameAs` entry to `youtube.com/@`, `/channel/`, `/c/`, `/user/`; medium for an `<a href*=youtube.com>` (not watch, embed, shorts, playlist) with aria-label, title or img alt "youtube".
- `has_esg` (bool, link or code): high for hrefs, medium for anchors and B Corp.
  - Paths `/esg`, `/sustainability`, `/impact`, `/corporate-responsibility`, `/csr`, `/rse` and the French, German, Dutch, Italian, Spanish, Portuguese and Swedish sustainability paths; `bcorporation.net`; PDFs named like `sustainability…report`, `esg`, `impact-report`; anchors esg, sustainability, impact report, corporate responsibility, social responsibility, environmental policy, responsibility, commitment, stewardship or sustainability.
  - Anchors also match développement durable, RSE, Nachhaltigkeit, duurzaamheid, sostenibilità, sostenibilidad, sustentabilidade, hållbarhet, bæredygtighed and bærekraft. Also green policy, sustainability policy, sustainable development, our impact, CSR, responsabilidad or responsabilidade social, responsabilità sociale, sürdürülebilirlik, miljöarbete, miljøpolitik, Umweltschutz, Umweltpolitik, engagement sociétal, duurzaam ondernemen and MVO, with matching paths (`/green-policy`, `/environmental-policy`, `/responsabilidad-social`, `/umwelt`, `/miljo`, `/surdurulebilirlik`, `/mvo`).
  - Sold services are skipped: links whose anchor reads like "ESG services" or "sustainability consulting", or whose path has a services, solutions, consulting, expertise, themes, courses or training segment.
  - B Corp: a `bcorporation.net` link or an `img` alt, title or src matching b corp, bcorp, certified b corporation sets `has_esg` true (medium). Alt and title text over 8 words is a caption and is skipped. There is no separate B Corp column.
  - Headings: a Markdown heading (levels 1 to 4) containing sustainability, esg, corporate or social responsibility, environmental policy or their French, German, Dutch, Italian or Spanish forms sets `has_esg` true (medium, rule `esg.heading`, `internal/detect/trust_esg.go`).
  - Headings are skipped when the heading is a link (an article teaser), names a sold service ("ESG services"), or sits on a page under a blog, news, insights, articles, posts, journal, press or events path, or on a services page.
- `has_dpa` (bool, link): high for hrefs, medium for anchors.
  - Paths `/dpa`, `/legal/dpa`, `/data-processing`, `/data-processing-agreement`, `/data-processing-addendum`; anchors dpa, data processing agreement or addendum.
  - `trust.` subdomain only if the anchor or linked page title or h1 mentions trust center, security, compliance, soc 2, iso 27001, subprocessors, gdpr, dpa or data processing.
  - Trust portals: `*.safebase.io`, `app.vanta.com/…trust`, `trust.drata.com`, `drata.com/…trust`, `whistic.com`.
  - Fails: an anchor naming the Data Protection Act ("UK Data Protection Act 1998 (DPA)") is the law, not an agreement.
- `site_languages` (list, code, high): `<html lang>` (`site_languages.html_lang`), `<link rel=alternate hreflang>` with `x-default` skipped (`site_languages.hreflang`), and the site row `site_language` (`site_languages.detected_language`). Reduced to the primary subtag (`en-GB` to `en`).
- `has_academy` (bool, link): high for own links on an `academy.` or `akademie.` subdomain or an academy path (`/academy`, `/akademie`, `/akademi`, `/academie`, `/academia`, `/accademia`, `/akademia`, `/schulungen`, `/seminare`); medium for an own, non-home, non-file link whose text names academy, Akademie, académie, academia, accademia, akademia, learning center, Schulungen or Seminare. Anchors naming schools (school, Christian, Montessori, nursery, charter, high school, music), awards, police or military academies, history, finance or magnet programmes, daycare, gardens, kindergartens or conferences (Tagungen) are denied. Course and masterclass words (courses, cursos, corsi, kursy, formations, e-learning, masterclass) are not used: on model-ladder they were wrong 3 times in 4.
- `has_newsroom` (bool, link): high for paths and subdomains, medium for anchors.
  - `press.` or `newsroom.` subdomain; paths `/press`, `/newsroom`, `/press-releases`, `/press-room`, `/pressroom`, `/press-centre`, `/press-center`, `/media-centre`, `/media-center`, `/media-coverage`, `/in-the-news`, `/in-the-press`, `/press-coverage`, and the `/about/` and `/company/` forms of press and newsroom.
  - Also `/pages/press`, `/pages/press-praise` and the German, Spanish, French, Italian and Czech press paths (`/presse`, `/pressemitteilungen`, `/pressespiegel`, `/prensa`, `/sala-de-prensa`, `/espace-presse`, `/salle-de-presse`, `/revue-de-presse`, `/communiques-de-presse`, `/rassegna-stampa`, `/comunicati-stampa`, `/napsali-o-nas`, `/tiskove-zpravy`).
  - Anchors newsroom, press room, press releases, media centre, in the news, in the press, press & reviews, press features, press & praise, press coverage, media coverage, press kit, media relations, and press words in German, French, Spanish, Italian, Dutch, Swedish, Czech, Korean, Japanese and Chinese. Anchors with library or catalog are skipped. Bare `/news` and a bare "press" anchor do not count.
  - Also anchors media room and media releases, Dutch persberichten, Swedish pressmeddelanden, Norwegian pressemeldinger, Finnish tiedotteet, Turkish basın bültenleri, Polish dla mediów, Chinese 公司新闻, and paths `/media-room`, `/mediaroom`, `/media-releases`, `/press-release`, `/imprensa`, `/stampa`, `/pers`, `/persberichten`. A bare press word (Press, Presse, Prensa, Imprensa, Stampa, Pers, Prasa, Basın) counts only as the whole text of an own link; anchors naming printing, pressure, heat, hydraulic, wine or juice presses and machines are denied.
  - News page text (medium, rule `newsroom.news_page_text`): a fetched `news_press` page that says press release, news and press, for immediate release, media coverage, articles or mentions, in the news or press, or Pressemitteilung, communiqué de presse, nota de prensa, comunicato stampa, persbericht, pressmeddelande, pressemelding.
  - Nested segments (medium, rule `newsroom.segment`): an own link with a press segment at any depth (newsroom, press-releases, pressroom, press-coverage, media-coverage, in-the-press, pressemitteilungen, tiskovy-monitoring and similar, ignoring a file extension). A bare nested `press` segment does not count, since it also names products such as presses.
- `has_comparison_pages` (bool) and `competitor_names` (list): own links including sitemap.
  - `<a>-vs-<b>` slugs under any rule need one side equal to the own domain label, or the label plus or minus `ai`, `app`, `hq`, `io`, `co`, `com`. Third-party pairs such as `/compare/asana-vs-todoist` on another brand's site are dropped.
  - `comparison.root_path` (high): first segment `vs`, `versus` or `alternatives` plus a name segment. Bare `/alternatives`, `/vs`, `/versus` are medium and need an anchor saying alternative, compare, vs or versus.
  - `comparison.hub_path` (high): first segment `compare`, `comparison` or `comparisons` followed by an `<a>-vs-<b>` or `<x>-alternative(s)` slug. Bare `/compare` and shop `/compare/add/<id>` are excluded.
  - `comparison.slug_versus` (high): last segment `<a>-vs-<b>` with one side equal to the own domain label. The only rule applied under `/blog`, `/news`, `/guide` and similar folders.
  - `comparison.slug_alternative` (medium): last segment `<x>-alternative(s)` or `alternatives-to-<x>`, outside article folders, needing 2 or more such pages.
  - `competitor_names`: non-own slug sides with hyphens turned to spaces and `best-`, `top-`, `free-` prefixes and `-comparison`, `-review` suffixes removed, and a trailing `futures`, `staking`, `earn`, `margin` or `lending` removed. Dropped: 4 or more words, over 40 chars, template words (about, contact, shop, pricing), a leading your, other or the, a later word that makes it a title fragment (on, to, in, with, how, what, why, is, are, best), the own label, a last word that marks a topic (plan, guide, pricing, page, developers, cost, tier), or a name made only of category or material words (logging, product analytics, live chat, spreadsheets, wood pallet, wooden pallets). Max 50.
  - A link whose rule leaves no valid name (`/vs/logging`, `<own>-vs-<x>-guide`) is not a comparison page.
- `has_persona_pages` (bool, link): own links with `for-<role>`, `/for/<role>`, or a role segment under `solutions`, `teams`, `roles`, `personas` (first three segments, outside article folders). A `by-role`, `by-persona`, `by-team` or `by-job` segment after the root is skipped (`/solutions/by-role/<role>`). Anchors (`personas.role_anchor`, 1i3): two or more own links to different pages whose whole text is "For X" in English, German, Spanish, Portuguese, French, Dutch, Italian, Polish, Swedish or Norwegian ("For physicians", "Für Ärzte", "Para professores"), when at least one X names a job role (physicians, doctors, attorneys, teachers, nurses, dentists, architects, engineers, developers, marketers, accountants, controllers, auditors, recruiters, managers, founders, entrepreneurs, contractors, retailers, coaches and their translations). Ages, families, members, products and listing filters (for sale, for rent) never count.
  - Closed role list: marketers, sales, developers, engineers, product, designers, founders, agencies, HR, recruiters, finance, accountants, IT, security, support, customer success, operations, revops, executives, managers, analysts, data teams, legal, procurement. Teachers and educators are not roles.
  - Composite slugs also count: up to 3 words ending in a person noun (`mobile-developers`, `bloggers-creators`, `lead-generation-agencies`, `platform-engineering` and `design-engineering` by list), and a slug ending in `-for-<role>` (`cold-email-tool-for-recruiters`).
  - Under `/teams`, a bare function (marketing, sales, finance, IT) counts only when 5 or more are found, because an internal team directory lists a few. Person-noun slugs (`freelancers`, `creative-agencies`) always count.
  - 2 or more roles: high. One role: medium, only from `for-<role>`. A lone `/solutions/<role>` does not count.
- `last_website_update` (text, `YYYY-MM-DD`, code, medium): newest of sitemap `lastmod` (`last_update.sitemap_lastmod`), `Last-Modified` header on any page (`last_update.last_modified_header`), JSON-LD `dateModified` or `datePublished` (`last_update.jsonld_date`), home feed item dates (`last_update.feed_item`). `null` if none.
  - Skipped: sitemap `lastmod` within 24 hours before the sitemap read when shared by more than half the dated URLs or when the sitemap has under 3 dated URLs; header or JSON-LD dates within 24 hours of the fetch; dates before 1995 or more than a day after the fetch.
  - Fails: an edit on crawl day reads as the previous update.

### Product and developer

`internal/detect/product_api.go`, `product_mcp.go`, `product_demo.go`, `product_trial.go`, `product_mobile.go`, `product_integrations.go`, `content_knowledge.go` (`docsKind`).

- `has_api_docs` (bool, link or code): high for hrefs, medium for anchors and `/docs`.
  - Subdomains `developer.`, `developers.`, `api.`, `docs.` (when not help-like). Paths: exactly `/api`; `/docs/api`, `/developers`, `/developer`, `/api-reference`, `/api-docs`, `/api/docs`, `/api/reference`, `/api/documentation` and below; `/docs` with API terms. Deeper `/api/…` and `/reference` are excluded.
  - Hosts `readme.io`, `documenter.getpostman.com`, `stoplight.io`. Code on any page: `redoc`, `swagger-ui`, `swagger.json`, `openapi.json`. Anchors (medium): API documentation, API docs, API reference, developer docs or documentation, developer portal, documentation technique, API-Dokumentation, Entwickler-Dokumentation, documentación de la API, documentação da API, desarrolladores, développeurs, Entwickler; anchors naming jobs, careers or hiring are denied.
- `has_mcp` (bool, text or link): medium for text, high for links.
  - Text: model context protocol, mcp server(s), mcp integration(s), remote mcp, or uppercase `MCP` within 100 chars of ai, agent(s), agentic, llm(s), claude, cursor, chatgpt.
  - Links: internal host starting `mcp.`; a path segment containing `mcp-server(s)`; a segment `mcp` first or after docs, developer(s), integrations, api, ai, features, product(s). Never together with an article folder (`blog`, `news`, `articles`, `posts`, `insights`, `stories`, `press`, `newsroom`) or a year segment. `github.com/<org>/<repo>` with `mcp` in the repo name.
  - Fails: text needs only AI context, not a product claim, so a news item about MCP on home counts.
- `offers_demo` (bool): medium for text and anchors, high for slugs and schedulers.
  - Text: (book, request, get, schedule, see) a demo with optional free, live, personalized, custom, quick, product, 15-min, 30-min; "talk to sales" (medium).
  - Slugs in the first two segments: `demo`, `request-demo`, `book-demo`, `request-a-demo`, `book-a-demo`, `get-a-demo`, `get-demo`, `schedule-demo`, `schedule-a-demo`, `demo-request`, `see-a-demo`. A Calendly or Chili Piper URL containing "demo".
  - Text also: free demo, demo call, Portuguese and Spanish (agende, solicite, pedir) uma or una demo or demonstração, French demander or réserver une démo, German demo anfordern, buchen or vereinbaren, Dutch demo aanvragen, Italian richiedi or prenota una demo, Indonesian lihat demo, Swedish boka demo.
  - A demo anchor counts only on an own link (a platform's "Get a demo" on a hosted site does not); `/tag/demo`, `/category/demo` and `/blog/demo` are not demo pages.
  - Fails: any `demo` segment is high, including free-sandbox `/demo` pages.
- `has_free_trial` (bool, text, medium): free trial, N-day (free) trial, try (it) (for) free, start (your or a) free trial. "No credit card required" is extra evidence only.
  - Pages whose path names terms, agreement, conditions, legal, privacy, policy, EULA or disclaimer are skipped: trial wording there is boilerplate.
  - Also: free for N days; German kostenlos testen, kostenlose Testphase, Testphase starten, Probeabo; Dutch gratis proberen, proefperiode; French essai gratuit, période d'essai; Spanish and Portuguese prueba gratis, teste grátis, período de prueba; Italian prova gratuita; Danish, Norwegian and Swedish prøveperiode, provperiod; Turkish ücretsiz deneme; Polish darmowy okres próbny. "Risk free for 30 days" is a money-back guarantee and is skipped.
  - Fails: "try for free" matches freemium calls to action. Questions ("is there a free trial?") are skipped (`notQuestion`, `internal/detect/text.go`).
- `has_mobile_app` (bool, link, code or text): high for store links and metas, medium for anchors, badge alt text and text.
  - `apps.apple.com` or `itunes.apple.com` `/app/…/id<digits>`; `play.google.com/store/apps/details?id=`; `*.app.link` and `*.onelink.me` when own or in header, nav or footer; metas `apple-itunes-app`, `google-play-app`.
  - Anchors: download on the app store, get it on google play, download the app, available on the app store. Badge `img[alt]` also accepts bare "app store" or "google play".
  - Text (`mobile.app_text`): "our app", "download the app", "notre application mobile", "unsere App", "nuestra app", "aplicación móvil", "aplicativo", "aplikacja mobilna", "onze app" or "mobilní aplikace" within 200 characters of app store, google play, ios, android, iphone or QR code. Also (1i3): download or install (the or our) ... mobile app or application, Italian, Spanish, Portuguese, French, German and English "download the app" forms (scarica l'app, descarga la app, baixe o app, téléchargez l'app, App herunterladen), Norwegian "appen vår", Turkish "uygulamayı indir", and "app for Android, iOS or iPhone". "Our app development", "app design", similar service phrases and the NHS App are skipped.
  - Links found on article pages (`og:type` article, article JSON-LD or `article:published_time`) and links to the NHS App are skipped, since they point at someone else's app.
  - Hosted tenants: when the site redirects to a page on another host whose path contains the site's name (`x.booksy.com` to `booksy.com/en-us/123_x`, `x.com` to `linktr.ee/x`), only evidence from that page counts, and store links or metas naming the host but not the site are skipped.
  - Smart-banner metas record the `app-id=…` value as the matched trigger.
- `integration_names` (list, code, high): names from the integrations page.
  - Source must pass page-type validation (see Corporate) and is skipped on a soft-404 title or h1.
  - Source path must end in an integrations-like word (the last `-`, `_` or `.` token of the last segment is `integrat*`, `connect*`, `plugin(s)`, `marketplace`, `app`, `addon(s)`, `extension(s)`, `partners` or `ecosystem`), so a single integration detail page (`/integrations/gong`) or `/integration-classes` is skipped.
  - Source is skipped when its path contains `apps` (`/apps`, `/apps-and-integrations`), or its path, title or h1 names system integration (`system integrat*`, `systems integrat*`), since these list own apps or sell integration services (`ExcludedIntegrationSource`). The LLM fallback skips the same integrations pages.
  - Source title and markdown must hold 3 integration cues (`integrat`, `connect`, `plugin`, `works with`, `zapier`, `sync`, `api`, `compatible`, `add-on`), so a `/marketplace` page of unrelated goods is skipped.
  - A page linking to an App Store or Play listing outside header, nav and footer counts only with 10 or more names; fewer means it is the company's own mobile app page.
  - Source title, HTML `<title>` or a non-chrome `h1` must name integrations (`integrations`, `integrated apps|tools|partners|platforms|services`, `integrate(s) with`, `plug-ins`, `app|apps|integration|partner marketplace|directory|store|gallery|library`, `works with`, `connect(s) with|to`), so a singular "Systems Integration" service page or an own-apps page is skipped. The matched phrase is the proof's `matched`.
  - Names come from `img[alt]` in main, section, li, a, article; `h3` to `h5` in `a` or `li`; `h3` to `h4` in `article`; `h3` to `h5` or `strong` in `[class*=card]`.
  - Excluded blocks: header, nav and footer elements; blocks whose class or id token starts with footer, nav, menu, social, share, modal, cookie or breadcrumb (also after one prefix word, as in `site-footer`) or starts with header; images and headings linking to a social or review host.
  - Dropped names: phrases with a lowercase joining word (to, and, for, of, with, your, our, the, on, in), such as "Commerce to ERP".
  - Child links: an `a[href]` outside header, nav and footer whose path is one segment under the source path names the integration by its `aria-label`, inner `img[alt]` or text; with no usable text the slug (`google-sheets` becomes "Google Sheets") is used when 8 or more such links exist.
  - Kept: 2 to 40 chars, 4 words max, own label dropped, generic labels ("view all", "learn more") of 2 words or fewer dropped, category labels (collaboration, crm, desktop app, guides) dropped, suffixes logo, icon, image stripped, prefixes such as "learn more about" or "connect with" and a trailing "integration" stripped; names with an underscore, the word graphic, a leading count such as "275+ " or ending in "more" dropped. Deduped case-insensitively, sorted, max 200.
  - The LLM fallback ([GUIDE_PIPELINE](GUIDE_PIPELINE.md#extraction-fallback)) adds names to this list and never removes them.
  - Needs 3 or more names; the first page with 3 or more wins. A selected page that failed to fetch gives `null`. LLM fallback: [GUIDE_PIPELINE](GUIDE_PIPELINE.md#extraction-fallback).

### Pricing

`internal/detect/pricing.go` (flow, variants), `pricing_cards.go` (`planCards`), `pricing_amounts.go` (price regex), `pricing_select.go` (lowest, highest, card flags), `pricing_text.go` (text rules), `internal/llm/pricing.go` and `decide_pricing.go` (LLM decision). `internal/crawl/pricing.go` uses `detect.PricingTextAmounts` to decide rendering.

- `lowest_price_amount`, `highest_price_amount` (number, code or llm): high; medium when from annual or the LLM.
  - Plan cards (`planCards`): from toggled monthly and annual HTML, or the single HTML. Struck prices (`s`, `del`, `strike`, `line-through`), old-price and compare-at classes, FAQ and add-on sections, and `<details>` summaries ending "?" are stripped first. Cards with placeholder text (lorem ipsum, dolor sit amet, "behind the word mountains", "pricing table style") are theme demos and skipped.
  - A card is 2 or more siblings (same tag and shared class, or both classless), 2 to 500 words, with a price, "custom"/"contact sales" or "free", and a heading, button, link, submit input, `th` or name-like class.
  - Price regex: currency before or after (`$`, `US$`, `CA$`, `C$`, `A$`, `AU$`, `€`, `£`, `¥` as JPY, usd, eur, gbp, cad, aud); ranges supported. Skipped when preceded within 40 chars by save, discount, was, regular, originally, compare at, value, worth, reduced from; when preceded by typical, estimated, example, average; when near add-on, additional, extra, overage; when preceded by a utility charge (service, energy, minimum, monthly, base, fixed, customer, delivery, meter, usage, horsepower or demand charge); with a trailing `+`; or when followed by off, discount, savings. Doubled prices (`€820820€`) read as 820.
  - Period from 40 chars after the price, then card text, then toggle label: `/mo`, per month, monthly (and `pro Monat`, `par mois`, `por mes`, `per maand`, `per mese`, `månedlig` and their yearly forms) give `month`; `/yr`, annual give `year`; one-time, lifetime, once give `one_time`. Counted durations such as "10 Year Guarantee" or "2 months free" are removed first. A period read from card text away from the price is only ever `month`: a year word elsewhere in the card ("2 visits per year") never makes the price annual. A price followed by a one-off unit (`/ song`, per night, per session, per m2) never takes the card-wide period. Annual prices are divided by 12 and stored as `month` (derived, medium). `/month` glued to the next word (`$12per user/monthsave 25%`) still gives `month`.
  - Usage rates: a price followed by a usage unit (per GB, CU, hour, minute, request, message, credit, token, million, event, query) is a usage rate. It still counts for `has_pricing_with_amounts` but never feeds the lowest or highest price or `has_subscriptions`, and a card prefers its non-usage price. Prices with more than 2 decimals (`$0.222`) are read whole.
  - Selection: candidates are monthly-labelled variants with an amount above 0, else all cards. Only the most common currency is used (ties: first seen), monthly preferred. When any recurring card shows a monthly price, annual prices divided by 12 are not used for the lowest or highest price. One-time and period-less cards still set `has_pricing_with_amounts` but never the lowest or highest price. Lowest is the smallest low end above 0, highest the largest high end. No currency conversion. Custom cards never feed the highest price.
  - Fails: single-plan pages, headless or buttonless tables and image prices give no card.
  - LLM decision (only with `--llm`, [GUIDE_PIPELINE](GUIDE_PIPELINE.md#snippet-decisions)): reads pricing page lines with a currency amount and returns the plan prices, which replace the rule values; none when the lines show no plan prices (class fees, rent, one-off product prices, typical or estimated spend, usage rates, utility charges, donations and sponsorships). Pricing pages with placeholder text are not sent. Prices for a longer commitment to the same plan (1-year, 3-year), per extra member or item, and products priced only per year beside monthly plans (domains, domain privacy) are not separate plans. When a plan shows two prices side by side with billed annually or a saving, the higher one is the monthly-billing price (the crossed-out monthly price markdown cannot show as struck). A price line is joined with the short line above (plan name) and, when it names no period, with up to 2 short lines below (`/ month`, `Per user, per month billed annually`). A short billing note right after the block (billed annually, save 14%) is joined too, and lines already joined into a block are not sent again. Lines containing typical, estimated or for example are not sent. Sections headed add-ons or extras are not sent. Each plan gives one price: the price billed monthly when a plan shows both monthly and annual billing, the annual price only when no monthly price is shown, never a struck regular price, and the regular price after an introductory one. A tier that shows a price is never custom, so it can be the highest price. A plan is kept only if `raw_price_text` is verbatim in a candidate line, contains the amount digits (or the amount over 1000 when the text says `$5K`, read as 5000) and is not followed by a usage unit (per GB, request, message, credit, night, session). Medium, method `llm`.
- `has_subscriptions` (bool, code or text): high for cards and apps, medium for text.
  - Monthly or yearly priced cards, or 2 or more distinct monthly or yearly prices in pricing text. One add-on line does not count, two do.
  - LLM decision (only with `--llm`): decides from recurring-billing lines whether the company sells a subscription; it can add `true` and clear a card or price-text `true` (rent, financing and payment plans, one-off prices, donations and sponsorships, utility charges, subscriptions sold by other companies and free newsletters do not count; pages with placeholder text are not sent).
  - Any content page with Recharge, Skio, Loop, Ordergroove, Bold Subscriptions or Smartrr assets, or "subscribe & save", "subscribe + save", "subscribe & get", "subscription box", outside image descriptions (`[img: ...]`). Pricing text on a page with placeholder text does not count.
  - No pricing page selected: falls back to `false` (home is the required page) but can still be true from content pages; prices are `null`. Pricing page selected but failed: `null` unless set elsewhere.

### Commerce

`internal/detect/commerce_platforms.go` (`detectStorePlatforms`), vendor scripts via `detectVendorWidget`. All pages, code, high. No store signal needed.

- `is_shopify` (bool): `cdn.shopify.com` or `Shopify.theme` (`shopify.platform_code`), or Wappalyzer exactly `Shopify`.
- `is_woocommerce` (bool): `/plugins/woocommerce/` assets, `wc-ajax`, `woocommerce-no-js` body class, `wc_add_to_cart_params` (`woocommerce.platform_code`), or Wappalyzer exactly `WooCommerce`.
  - A plugin loaded without selling counts. Theme CSS that only names WooCommerce classes (`.woocommerce-page`, Divi) does not.
- Other platforms (BigCommerce, Magento, Salesforce Commerce Cloud, Wix Stores, Squarespace Commerce, PrestaShop, Shopware, Ecwid, Snipcart) are not output. JSON-LD Product prices and cart links set nothing.

### Reviews

`internal/detect/reviews.go`, `reviews_google.go`, `reviews_testimonials.go`. Pages: all content pages (every fetched type except team).

- `has_reviews` (bool, code, link or text): high for a vendor asset; medium for a review platform link, review embed, visible rating or structured data.
  - Vendor needle (`reviews.vendor_asset`, high) in script src, img, iframe, form action, embed or object source, class or id; inline script text and `<link>` hrefs never count: Trustpilot, G2 (including `images.g2crowd.com`), Capterra, TrustRadius, Gartner Peer Insights, Clutch, Trustindex, EmbedSocial, Reviews.io, Yotpo, Judge.me, Okendo, Stamped, Bazaarvoice, PowerReviews, Birdeye, Podium (`reviews.podium.com`, `podium.com/reviews` only; `connect.podium.com/widget.js` is its chat), Tripadvisor. Trustpilot counts only from a `trustpilot-widget` element or an iframe, never from the bootstrap script alone. Clutch counts only from a script, iframe or widget class. Yelp counts only from a script or iframe.
  - Review platform link (`reviews.vendor_link`, medium, link): an `<a>` to any vendor above or to Yelp, HomeAdvisor `/rated` or PagesJaunes `/pros/` counts only when its text, aria-label, title, image alt or a parent of 200 characters or fewer holds a review word, as in "Lees meer reviews op TripAdvisor". Social icons do not count.
  - Also vendors Avis Vérifiés, ProvenExpert, Feefo, eKomi, Kiyoh, Trusted Shops, Qualizorg and OMR Reviews.
  - Write-a-review links and assets (`writereview`, `/evaluate`, "leave a review", "write a review", "review us") never count.
  - BBB never counts: its seals and profile links are accreditation, not reviews.
  - Review embed (`reviews.review_embed`, medium, code): a third-party iframe whose path has a `review` or `reviews` segment.
  - Visible rating (`reviews.rating_text`, medium, text): a rating such as `4.8 / 5`, `4,9/5`, `5 out of 5`, `4.50 von 5`, `4.8` or `5,0` within 60 characters before or 30 after a review word (reviews, ratings, rated, stars, ★, ⭐, Trustpilot, omdömen, avis, Bewertungen, recensioni, reseñas, opiniones, opinie, beoordelingen, anmeldelser, arvostelut, avaliações, отзывы, yorum and similar), as in "4.8 / 5 baserat på 357 omdömen" or "5,0 w Google Reviews". A review source must also sit in that window: a review noun in any of those languages, "ratings", or Google, Trustpilot, Yelp, Tripadvisor, Facebook, Feefo, ProvenExpert or Trustindex. "Rated 5 out of 5" over a quote, "4.9 stars" and "3.5 star" hotel classes alone do not count. Markdown `**` bold marks are removed first. Numbers touching a currency symbol or percent sign and bare integers are ignored. Pages typed `trust_security_legal` are skipped.
  - Structured data (medium, `reviews.jsonld_rating`): JSON-LD `AggregateRating` or `Review`, or any object with an `aggregateRating` or `review` key, counts only when the page text also shows its `ratingValue`, `reviewCount` or `ratingCount` next to a review word; matched is that visible text. A visible `reviewBody` alone does not count. Microdata counts only for an `AggregateRating` itemtype; matched is the itemtype.
  - Fails: broad needles (`reviews.io`, `yotpo-`, `jdgm-`); a visible rating with a review word is accepted whoever it is about.
- `has_google_reviews` (bool, code or link): the site shows or collects Google reviews. `internal/detect/reviews_google.go`.
  - Widget asset (`google_reviews.widget_asset`, high) in script src, iframe, img, source or class: SociableKit (`sociablekit.com/google-reviews`, `sk-ww-google-reviews`), Trustindex (`wp-reviews-plugin-for-google`, `trustindex.io/assets/platform/google`), Widget for Google Reviews (`widget-google-reviews`), Google Places Reviews (`google-places-reviews`, `wp-google-places-review-slider`), Elfsight (`eapps-google-reviews`), Featurable, Reviews On My Website.
  - Review link (`google_reviews.review_link`, medium, link): an `<a>` to `search.google.com/local/writereview`, `search.google.com/local/reviews` or a `g.page/r/.../review` short link.
  - Reviewer and search links (`google_reviews.review_link`): `google.<tld>/maps/contrib/` reviewer profiles and `google.<tld>/search?...reviews`.
  - Page text (`google_reviews.text`, medium): "Google reviews" and its German, Dutch, Swedish, Danish, Finnish, Turkish and Polish forms; a review word followed by Google ("avis Google", "recensioni Google", "avaliações no Google", "reviews on Google"); "the source of the review is Google"; a decimal rating on Google ("4.9 on Google", "Google 4.9 ★"). Blog, news, privacy, policy, terms, legal and cookie pages are skipped; review management, generation, growth, automation, software, marketing and Google Business Profile services are skipped.
  - Map embeds, `google.com/maps/place` and directions links never count.
  - Fails: a generic Elfsight or Trustindex loader without a Google marker is missed; script-only widgets on pages kept as plain HTML are missed.
- `has_testimonials` (bool, code, text or link): medium; high for a widget script, iframe or class. Any one rule:
  - `testimonials.container`: class or id containing `testimonial` holding 8 or more words.
  - `testimonials.review_card` (1b2): an element outside header, nav and footer whose class has a review card token (`review`, `reviews`, `review-text`, `review-card`, `review-content`, `testi`, `testimonio`, `depoimento`, `avis`, `témoignage`, `kundenstimmen`, `recensione`, `opiniones`; not `preview`) holding 8 or more words. The LLM decision can clear it.
  - `testimonials.heading`: heading under 80 chars such as testimonials, what our customers are saying, hear from our customers, kind words, loved by.
  - `testimonials.attributed_quote`: `blockquote` of 8 or more words with attribution up to 120 chars in an inner `cite`, `footer`, `figcaption` or a sibling `figcaption` in the same `figure`. Blockquotes holding an iframe or classed `twitter-tweet`, `instagram-media`, `tiktok-embed`, `reddit-card`, `bluesky-embed`, `text-post-media` are skipped.
  - `testimonials.vendor_asset`: Senja, Testimonial.to, Shapo, Trustmary, Famewall, Endorsal, Boast, Spectoos, Strong Testimonials. High; an `<a>` is medium; the vendor's own domain is excluded.
  - Review platforms and JSON-LD `Review` are not used here.
  - LLM decision (only with `--llm`): decides from quoted lines and testimonial headings whether an attributed customer testimonial exists; it can add `true` and clear a container, heading or blockquote `true`.

### Trust, certifications and awards

`internal/detect/trust_certs.go`, `trust_awards.go`, `ownership.go`. Badges are `img` and `[role=img]`, read from alt, title, aria-label and src file name.

- `certs` (list, text or code): high if any badge matched, else medium. Pages: home, about, pricing, products, trust.
  - `SOC1` (soc 1, soc-1, soc1, soc i) and `SOC2` (soc 2, soc-2, soc2, soc ii, optional "type 1/2"; badge `aicpa`). A SOC 1 only badge is not SOC2. Roman forms need a space or hyphen and must not be followed by a letter or digit.
  - `ISO27001`, `ISO27701` (optional `iso/iec`), `ISO9001`.
  - `HIPAA`: "compliant", "certified" phrasing, or a badge reading the name alone.
  - `GDPR`, `CCPA` need a compliance claim (spec 5.3), read from the raw page Markdown so privacy policy text counts. A compliance phrase (comply, compliance with, meet the requirements of, obligations under, in accordance with, in line with, adhere to, abide by, on the basis of the statutory provisions, plus `gemäß`, `im Einklang mit`, `konform`, `conformément`, `cumple`, `cumplimiento`, `voldoet`, `i enlighet med`, `i samsvar med`, `i henhold til`, `overholder`, `noudattaa`, `supports`, `lawfully by`, Italian `nel rispetto`, `rispettando`, Spanish `cumpliendo` and similar) followed within 160 characters and the same sentence by GDPR, DSGVO, RGPD, AVG, the regulation's full name in English (singular or plural), German, French, Spanish, Dutch or Scandinavian, "Regulation (EU) 2016/679" in those languages, or CCPA; or the term followed by compliant, compliance, ready, konform, conform, conforme, aligned or proof. A match whose span names a legal obligation, lawful or legal basis, article or section number, or that is followed by an article number ("in accordance with GDPR article 6(1)(f)"), is a legal basis statement and is skipped. "On the basis of the statutory provisions" is no longer a claim. A requirement on others ("must comply", "in order to be fully compliant with") is skipped. `CCPA` counts only as "CCPA compliant", "CCPA-aligned" or "compliant with the CCPA" (spec 5.3); "this policy complies with the CCPA" boilerplate does not. A claim inside a question ("does your website comply with the GDPR?") is skipped. User rights ("your rights under the GDPR", "privacy rights under the CCPA", "in accordance with the GDPR, you can exercise these rights") are not a claim. This holds in Dutch, German, French, Spanish and Italian (`recht op`, `Recht auf`, `droit de`, `derecho a`, `diritto di` earlier in the sentence). A claim about tools, software, services, providers, partners, vendors, suppliers, plugins, apps or platforms ("GDPR-compliant tools") or about processors, suppliers or vendors "who" comply (Dutch `verwerkers` and `leveranciers` "die", German `Auftragsverarbeiter` "welche") is third-party and skipped. A badge reading `gdpr` also counts. `PCI_DSS`: "pci dss" followed by compliant, compliance, certified, certification, level 1 to 4 or validated; "pci compliant", "pci certified", "compliance with PCI", or a "pci" badge. A bare "PCI DSS" mention does not count.
  - `FEDRAMP`, `HITRUST`, `CSA_STAR`, `STATERAMP`, `CYBER_ESSENTIALS`.
  - Third parties: a cert other than `GDPR` and `CCPA` is skipped for a page when any mention there sits in a sentence crediting third parties, processors, data centres, or hosting, cloud or payment providers.
  - Badges whose text or src mentions wordpress, woocommerce, plugin or cookie, or whose text runs over 16 words, are skipped.
  - Every cert: a mention right after "such as", "like", "e.g.", "for example", "como" or "seperti" is an example, not a claim; a mention inside a URL (`…#pci-dss-compliance`) is skipped. A mention followed within 30 characters by hardening, implementation, consulting, training, course, formation, readiness, gap analysis, lead auditor or awareness is a service sold, not a cert held.
  - LLM decision (only with `--llm`): asks per cert whether the company itself holds it and removes the ones it does not (user rights under GDPR or CCPA and third-party compliance are not held); it never adds a cert.
  - Fails: a `gdpr`, `hipaa` or `pci` badge alt or file name sets the cert and lifts confidence to high. Phrases preceded within 80 chars by "working towards", "pursuing", "planning to", "preparing for" are skipped (`notAspirational`, `internal/detect/text.go`).
- `awards` (list, text, code or llm): always high; a finding that is not strict enough is dropped rather than reported at medium (Tom). Pages: home, about. Award names come from badges (alt, title, aria-label), the dictionary, Tom's list and short award lines; names inside longer sentences are never reported by the rules ([ADR 0022](../decisions/0022-award-names-from-short-lines.md)). With `--llm`, verified LLM names are added to the rule list ([ADR 0023](../decisions/0023-awards-llm-decision.md)). Method `code` when a badge matched, else `text`; `llm` when only the LLM found names.
  - Dictionary (`internal/detect/trust_awards.go`): Inc. 5000; LinkedIn Top Startups; Deloitte Technology Fast 500 and Fast 50; Forbes Cloud 100, AI 50, Best Startup Employers; Great Place to Work (needs ®, ™, "certified", "named", "ranked" nearby, or "GPTW"); Built In Best Places to Work; Best Places to Work; Gartner Magic Quadrant; Forrester Wave; G2 Momentum Leader, High Performer, Leader; Fast Company Most Innovative Companies; CB Insights AI 100; Stevie Award.
  - Tom's list (`internal/detect/award_terms.csv`, a copy of [company_awards_search_terms_v2.csv](../reference/company_awards_search_terms_v2.csv); `trust_awards_list.go`): 1,286 awards with their alternate phrasings, matched word by word ignoring punctuation and case, reported under the list name ("Webby Honoree 2022" becomes "Webby Award 2022"). One-word terms and terms the list marks as needing context ("Best Places to Work", "Product of the Year") count only in a badge. A term followed by companies, clients, customers, brands or a similar word is a customer description ("Fortune 500 companies") and is skipped. To update the list, replace both files with Tom's new export.
  - Page text: a year within 30 chars is required and appended ("Inc. 5000 2024"); without one the mention is dropped. Badges need no year and get one appended when present. Overlapping matches keep the longest. Badges with `g2` or `g2crowd` plus momentum leader, high performer or leader become G2 awards.
  - Precision guards (1b2): generic alternate phrasings ("five star", "top employers", "editors choice", `genericAwardPhrasings`) are not loaded; a badge or award line naming a jury, judges, a nomination, a shortlist, a sponsor, "powered by", a semi-finale, finale, mega event or grant notice, or a Mr., Mrs., Ms., Dr. or Prof. recipient is skipped (`awardBadgeSkip`); a one-word list term in a badge needs an award word: award, winner, won, honoree, finalist, gold, silver, bronze, ranked, best or top; a year alone is not enough (`awardBadgeCue`); a list term that the dictionary also defines, written exactly as its list name, needs the dictionary's context within 40 characters ("Great Place to Work" needs certified, named, ranked or ® like the dictionary rule; `withDictionaryContext`); a named award made only of weak words and a year ("Year 2022 Award") is dropped (`weakOnly`); an "of the year" title for a person (expert, lawyer, attorney, analyst, chef, doctor, founder, CEO) is a person's award, and a line holding one is skipped (`awardLinePerson`).
  - Named awards beyond the dictionary, badges only (`internal/detect/trust_awards_named.go`, rule `awards.named_badge`): in an image alt, title or aria-label (never the image file name), the words before "award", "awards" or "of the year" (up to 7, stopping at verbs, articles, punctuation, links, bullets and dashes, hash-like tokens and words glued to a year) become the name; a one-word name needs a year. A plural "awards" name needs a year in the name or later in the same clause. "Winner", "finalist" or "runner-up" of a named event needs a year in the name and stops at a Markdown link.
  - Skipped: "award-winning" and other "award-" adjectives (award-recognised, award-nominated), names that are only a count or a weak word (year, state, best, customer, previous, special), "employee of the year" style internal titles, awards to people (student, scholar, coach, player, teacher and similar in the name, or he, she, his, her earlier in the sentence), date phrases ("last course of the year"), jury and judge mentions, and names containing the company's own domain label, alone or spelled out as words (its own awards programme). A name contained in another is dropped unless it differs only by the year.
  - Also skipped in named badges (1b2): an "of the year" name ending in a calendar noun (time, event, night, day, season, party, holiday) and a name holding an image word (badge, logo, icon, image, banner, seal).
  - Short award lines (`internal/detect/trust_awards_lines.go`, rule `awards.named_line`): a Markdown line of 140 characters or fewer with no link, at most one pipe and no jury, nomination, shortlist, sponsor or "powered by" wording is read with the named badge rules; the name needs a year, holds no month or ©, and is dropped when it already holds a dictionary or listed award. Reported as written, lowercase ("2024 aslrra veterans engagement award").
  - LLM decision (`internal/llm/decide_awards.go`, rule `llm.awards`, `--llm` only): award-word lines and image descriptions from the home, about and award pages go to the snippet decision; at most 5 names are added, each with a verbatim quote that holds the name. Dropped: names with no award body or programme ("Platinum Award", "Winner 2021"), names over 8 words, names a rule name already covers (word order, years and one-letter spelling differences ignored), and quotes naming a client's award, a student contest or a ranking sales promise (`notCompanyAward`). See [GUIDE_PIPELINE](GUIDE_PIPELINE.md#snippet-decisions).
- `ownership_certs` (list, text): high when a certified pattern matched, else medium. Pages: home, about. Badge images use the same patterns plus bare `mbe`, `wbe` (high); `mbe-2c` style product model codes are not badges.
  - High: MBE, NMSDC, EDWOSB, WOSB, WBENC, WBE (each as its name, long form, or "certified" phrase).
  - Medium: M/WBE, Minority-Owned, Women-Owned, DBE (not a bare "DBE"), 8(a) with certified, program, business or firm, HUBZone, SDVOSB, VOSB, Veteran-Owned.

### Corporate

`internal/detect/corporate_programs.go`, `customers_case_studies.go`, `pagetype.go`.

Page-type validation (`internal/detect/pagetype.go`): partners, integrations and case-studies pages count only when all hold.

- Not an article: no `article:published_time` meta, no top-level or `@graph` JSON-LD `Article`, `BlogPosting`, `NewsArticle`, `TechArticle`, `Report`, `ScholarlyArticle`. Integrations pages skip this check when the URL is a keyword path outside an article folder (`blog`, `news`, `articles`, `posts`, `insights`, `stories`, `press`, `newsroom`), because some CMSs mark every page as an article.
- Title or h1 has a page-type keyword, or the URL is a keyword path.
- Linked from a menu (header, nav, footer, sitemap, or a body link on 2 or more pages) via a keyword path; unlinked probes need a keyword path themselves.
- A keyword path has 1 or 2 segments after the locale; one segment, split on `-`, `_`, `.` minus fillers (our, us, the, a, an, and, page, all, file extensions), is the keyword plus at most one token. `/partners`, `/company/partner-program`, `/become-a-partner` pass; `/mrbeast-partners-with-mastercard` and `/continuous-integration-explained` fail.
- A fetched but invalid page gives `false`, not `null`.

Attributes:

- `has_affiliate_referral_reseller_program` (bool, link or code, high only): own hrefs, network links and partner-tool assets. Anchor text and partners page text are medium, so they never count.
  - Paths `/affiliate(s)`, `/referral(s)`, `/refer`, `/reseller(s)`, `/affiliate-program`, `/referral-program`, `/become-a-reseller`, `/become-a-distributor`, `/channel-program`, and the Portuguese and Spanish reseller and affiliate paths (`/programa-de-canais`, `/afiliados`, `/revendedores`, `/seja-uma-revenda`, `/seja-um-revendedor`).
  - The partners page type also matches referral, referrals and refer a friend.
  - Networks: `partnerstack.com`, `impact.com`, `shareasale.com`, `rewardful.com`, `getrewardful.com`, `firstpromoter.com`, `tapfiliate.com`, `refersion.com`, `referralcandy.com`, `friendbuy.com`.
  - A URL linked anywhere as a disclosure or disclaimer, or with privacy, policy, terms or legal in its path, is skipped.
  - Also paths `/refer-a-friend`, `/referral-rewards`, `/partner-program`, `/partnerprogramm`, `/become-a-partner`, `/freunde-werben`, `/become-a-dealer`, `/dealer-application`, `/programa-de-afiliados`, `/programme-affiliation`, `/affiliate-programme`.
  - `/affiliates` and `/referrals` are ambiguous (affiliated organisations, patient referrals): they count only when the anchor or the linked page title or h1 names a program, earn, commission, refer a friend, join, become, rewards or partner.
  - Partner-tool assets on the partners page (PartnerStack, impact.com, Crossbeam, Impartner, Allbound).
- `has_case_studies` (bool, link or code): high for links, medium for cards and sitemap.
  - High: a validated, non-soft-404 case-studies page with 2 or more same-domain links outside header, nav and footer, each under the page path or matching `case-stud`, `customer-stor`, `success-stor`, `/customer(s)/`, `/stories/`, `/client(s)/`, `/portfolio/`, `/project(s)/`, `/reference(s)/` with 2 or more segments.
  - Targets whose last segment is itself an index word (`references`, `projects`, `portfolio`, `customers`, `clients`, `stories`, `case-studies`, `our-work`) are not stories, and links under the page path count only when the page path matches one of those patterns.
  - Medium: 2 or more distinct internal "learn more", "read more", "view details" or "see more" links outside header, nav and footer on a validated case-studies page whose own address is a story or project index (`case_studies.card_links`, `storyIndexPage`); a home or careers page classed as case studies does not count.
  - Medium, any page: 2 or more distinct internal "view project", "view case study", "read case study", "read the case study" buttons or their Dutch, French, Spanish and German forms (`case_studies.story_buttons`); 3 or more distinct links under `/case-studies/`, `/customer-stories/`, `/success-stories/` or `/projects/` with one more segment (`case_studies.project_links`); 2 or more distinct numbered labels such as "Fallstudie 1:" or "Case study 2:" (`case_studies.numbered_labels`).
  - Medium: 2 or more distinct card titles (first h2 to h4 in `article` or card, portfolio, project, case-study classes, outside header, nav and footer).
  - Medium, any page (`case_studies.section_headings`, text): an h1 to h4 of 60 characters or fewer outside header, nav and footer naming case studies, success stories, customer or client stories, casos de éxito, casos de sucesso, études de cas, Fallstudien, Referenzen, referenties, referencer, références, referencias or referenze, followed by 2 or more distinct deeper subheadings before the next heading of the same level. Headings that also say testimonial, partner or reviews are skipped.
  - Subheadings that are structure or page furniture (the problem, our solutions, challenge, results, approach, overview, subscribe, newsletter, address, call us, contact) are not stories (`genericStoryTitle`).
  - Medium, any page (`case_studies.titled_stories`, text, 1b2): 2 or more distinct h1 to h4 or link texts of 120 characters or fewer shaped `Case study: <name>`, `Customer spotlight: <name>`, `Étude de cas : <name>`, `Caso de éxito: <name>` (and similar) or `<name> case study`, outside header, nav and footer.
  - Medium sitemap fallback: 2 or more URLs under `/case-studies/`, `/case-study/`, `/customers/`, `/customer-stories/`, `/success-stories/`. `/portfolio/` is not used because it often holds galleries and theme demos.
  - Page-type keywords add portfolio, projects, our projects, references to the spec list, plus German, French, Spanish, Dutch and Portuguese equivalents (`fallstudien`, `referenzen`, `réalisations`, `casos de éxito`, `clientes`, `trabajos`, `proyectos`, `projecten`, `referenties`). `null` when the page was selected, failed, and the sitemap is empty.

### Locations

`internal/detect/locations_phone.go`.

- `hq_phone` (text, E.164): the highest-scoring valid number from contact, offices_locations, home and about. High for JSON-LD; medium for microdata, `tel:` or labelled text; low for unlabelled text. A support-labelled JSON-LD winner is medium.

| Source | Base score | Rule |
|---|---|---|
| JSON-LD `telephone`, non-denied object | 40 | `phone.jsonld` |
| JSON-LD `ContactPoint` (`contactType` as label) | 30 | `phone.jsonld_contact_point` |
| Microdata `itemprop="telephone"` outside Person, Product, Review, Event, JobPosting | 30 | `phone.microdata` |
| `tel:`, `callto:` links | 25 | `phone.tel_link` |
| Text after tel, phone, call, "number is", "appelez-nous au", "chiamaci al", "rufen Sie uns an", fixo, tlf, puhelin | 15 | `phone.labelled_text` |
| Unlabelled text on contact or offices pages, or another page's footer | 5 | `phone.unlabelled_text` |
| Unlabelled text in the home page body, including national numbers with a trunk 0 ("0161 627 0748") and US `1-888-...` forms | 0 | `phone.unlabelled_text` |

- Validation: `nyaruka/phonenumbers`. Region comes from the JSON-LD address country, then the ccTLD, then a country named in the home or contact page footer or address ("Oldham, United Kingdom", "Deutschland", "中国"), then the `<html lang>` region, then the language country (`phoneLanguageRegions`: English or none is US, `es` Spain, `de` Germany). Other languages give `null` for numbers without a country code. Trailing tokens are dropped until valid. Rejected: invalid, premium-rate, 2 or fewer distinct digits, `123456789` runs, US `555` exchanges.
- Score adjustments:
  - Page: contact +15, home +10, offices or about +5.
  - Nearest label before the number: fax rejects; main, head office, HQ, switchboard, office +20; sales -5; support, customer service -15; careers, press, billing, hotline -25.
  - Each extra page with the same number +5 (max +15). Footer +5. Toll-free -3.
  - Country versus JSON-LD address and ccTLD: match +10, mismatch -10. Generic ccTLDs (`.io`, `.ai`, `.co`, `.me`, `.tv`) give no country.

### DNS and email

`internal/crawl/mail_dns.go` (`lookupMail`), `internal/fetch/dns_mail.go` (`Resolver.Mail`); `internal/detect/dns.go` (`detectDNS`), `dns_mail.go`, `dns_verifications.go`, `dns_outreach.go`. Method code, high. Evidence URLs read `dns:<RECORD> <domain>`.

- Triage looks up MX, root TXT and `_dmarc.<domain>` TXT in parallel for the input host's registered domain, before the A lookup, so dead sites get them. One retry on non-not-found errors.
- Result: site row `mail_dns` {domain, mx, txt, dmarc}. If any lookup fails, `mail_dns` is absent and the six email and outreach attributes are `null` with `dns_not_checked`.
- `detectDNS` runs for every site.
- `domain_age` (text, code): the date the registered domain was first registered, as `YYYY-MM-DD`, from the site row `registration` {domain, date, source, url}. `internal/crawl/registration.go` (`lookupRegistration`), `internal/fetch/registry.go` (`Registry.Registered`), `internal/detect/dns_registration.go`.
  - RDAP (`domain_age.rdap_registration`, high): the `registration` event from the TLD's RDAP server, found in the IANA bootstrap file `data.iana.org/rdap/dns.json` (loaded once per process, retried until it loads).
  - Wayback (`domain_age.wayback_first_capture`, medium): when RDAP has no server or no date (for example `.de`), the first capture in the Wayback Machine CDX index.
  - Runs only for live sites, in the background while phase 2 crawls, and waits before the site row is written. `PAGELODE_REGISTRY_CONCURRENCY=0` turns it off.
  - Fails: a dropped and re-registered domain shows the new registration date; Wayback dates are the first archive, not registration.

- `email_provider` (text): from the MX suffix (`email_provider.mx_host`), or SPF include and redirect domains when MX is a gateway or unknown (`email_provider.spf_include`).
  - Values: `microsoft_365` (`mail.protection.outlook.com`, `mx.microsoft`), `google_workspace` (`google.com`, `googlemail.com`), `zoho`, `ionos` (`1and1`, `kundenserver.de`, `perfora.net`), `godaddy` (`secureserver.net`), `hostinger`, `ovh`, `namecheap` (`privateemail.com`, `registrar-servers.com`), `rackspace` (`emailsrvr.com`), `proton`, `fastmail` (`messagingengine.com`), `yandex`.
  - No MX gives `none` (`email_provider.no_mx`); no match gives `other` (`email_provider.unknown_mx`).
- `email_security_gateway` (text): from the MX suffix. `proofpoint` (`pphosted.com`), `proofpoint_essentials` (`ppe-hosted.com`), `mimecast`, `barracuda` (`barracudanetworks.com`), `cisco` (`iphmx.com`), `broadcom` (`messagelabs.com`), `trend_micro`, `sophos`, `hornetsecurity`, `forcepoint` (`mailcontrol.com`), `spamtitan`, `spamexperts` (`antispamcloud.com`), `cloudflare` (`mxrecord.io`, `mxrecord.mx`); else `none`.
  - Fails: gateways that do not appear in MX (Abnormal, Ironscales, Microsoft Defender) are invisible. SiteGround and MailChannels are not counted.
- `email_senders` (list): SPF include and redirect domains. `mailchimp` (`mcsv.net`, `mandrillapp.com`), `sendgrid`, `mailgun`, `amazon_ses`, `hubspot` (`hubspotemail.net`), `mailjet`, `brevo` (`sendinblue.com`, `brevo.com`), `salesforce_marketing_cloud` (`exacttarget.com`), `salesforce`, `zendesk`, `postmark` (`mtasv.net`), `constant_contact`, `mailerlite`, `sparkpost`, `freshdesk`, `intercom`. `[]` without SPF or a known sender. Nested includes are not expanded.
- `dmarc_policy` (text): `p=` of the `v=DMARC1` record: `none`, `quarantine`, `reject`; `invalid` when no valid `p`; `missing` when no record. `sp=` and `pct=` are ignored.
- `domain_verifications` (list): root TXT token prefixes. `google` (`google-site-verification=`), `microsoft` (`MS=`), `meta`, `apple`, `atlassian`, `docusign`, `adobe` (`adobe-idp-site-verification=`), `stripe`, `zoom` (`ZOOM_verify_`), `slack`, `openai`, `anthropic`, `brevo` (`brevo-code:`, `sendinblue-code:`), `zoho`. `[]` when none.
- `runs_cold_email` (bool, dns, high or medium): SPF include and redirect domains naming a cold outreach tool (`cold_email.spf_include`, high, `matched` the include host). Hosts: `reply_io` (`spf.reply.io`, `_spf.reply.io`), `woodpecker` (`spf.woodpecker.co`), `klenty` (`spf.klenty.com`), `mixmax` (`_spf.mixmax.com`), `yesware` (`_spf-a.yesware.com`, `_spf-b.yesware.com`). Mail DNS present and no host gives `false` (medium, `cold_email.no_known_tool`); no `mail_dns` gives `null` with `dns_not_checked`.
  - Fails: Instantly, Smartlead, lemlist, Apollo, Outreach, Salesloft, Mailshake, Saleshandy, QuickMail and Snov.io send through the customer's own mailboxes or publish no SPF include, so they are invisible. Nested includes are not expanded and no TXT verification tokens are read.
- `dns_provider` (text): nameserver suffix from the nameservers triage saved, no new lookup. `godaddy` (`domaincontrol.com`), `cloudflare` (`ns.cloudflare.com`), `wix`, `ionos` (`ui-dns.*`), `google_cloud_dns`, `hostinger` (`dns-parking.com`), `bluehost`, `siteground`, `ovh`, `squarespace`, `namecheap` (`registrar-servers.com`), `digitalocean`, `ns1`, `akamai`, `route_53` (`awsdns-`), `azure` (`azure-dns.`); else `other`. No nameservers saved gives `null` with `no_nameservers`.

### Customers and business model (LLM)

`internal/llm/classify.go`, `classify_decode.go`, `bundle.go`, `pages.go`, `taxonomy.go`; `internal/detect/product_ai.go` (AI prefilter, `deriveAIEnabled`), `product_crypto.go` (crypto prefilter), `locations_region.go` (LLM hint), `run.go` (null forcing). The LLM step is described in [GUIDE_PIPELINE](GUIDE_PIPELINE.md#llm-step).

Without `--llm`, or when the call fails, these are `null` (`llm_not_run`, `llm_error`). Only the AI prefilter `false`, the crypto prefilter `false` and `is_saas` come from code.

- `business_model` (text, llm): `B2B`, `B2C`, `B2B2C`, `D2C` (a brand selling its own products from its own store), `Marketplace` (a two-sided platform as the core business), or `null`. Organisations serving individuals or the public (restaurants, clinics, schools, charities, clubs, trades for homeowners) are `B2C`; `null` only when the input shows nothing about the company. Confidence from the model; `low` if no quote verifies.
- `is_saas` (bool, derived, medium): `has_login` plus any of `has_free_trial`, `has_api_docs`, `has_comparison_pages`, `offers_demo` (`deriveSaaS`, rule `saas.signals`). No LLM. Never true on a Shopify or WooCommerce store: a shop login is a customer account. The login must be on the company's own domain: a client portal on another company's domain is not its software.
- `is_ai_native`, `is_ai_enabled` (bool, text then llm): the AI prefilter looks for ai, artificial intelligence, machine learning, ml, llm, large language model, generative ai, genai, gpt, ai agent, agentic, copilot, nlp, computer vision, neural, predictive model, ai-powered, ai-driven in home and products text (`detectAIPrefilter`).
  - Zero hits: both are `false` (high) and the LLM skips them. It never sets `true`.
  - An AI-powered platform for another job (scheduling, estate planning, video analytics) is `is_ai_enabled` only; `is_ai_native` needs the AI itself (a model, agent, assistant or copilot) to be the product, and is `false` for service company types such as Agency and Consulting (`nativeNeedsProduct`).
  - Needs a home or products page with markdown, else it writes nothing. With hits, the LLM decides; `is_ai_native` true implies `is_ai_enabled`.
  - Fails: "ai" matches as a word, so the prefilter is cheap but noisy; the LLM resolves the hits.
- `industries_of_customers` (list, llm): from the 26-industry taxonomy, most frequent first: Agriculture & Forestry; Mining; Oil & Gas; Energy & Utilities; Construction; Manufacturing; Wholesale & Distribution; Retail & E-commerce; Transportation & Logistics; Media & Entertainment; Telecommunications; Software & SaaS; IT Services; Financial Services; Insurance; Real Estate; Professional Services; Marketing & Advertising; Education; Healthcare; Life Sciences & Pharma; Hospitality & Food Services; Travel & Leisure; Consumer Services; Nonprofit; Government & Public Sector.
  - Counts: a sector the input names as a customer or client group (we serve, we work with, the Industries page, case studies, portfolio clients described by type), all of them when the site says it serves every sector. Sector lists written as "from X to Y" or "experience in X, Y or Z" count, and so do the sectors a company builds software, websites or marketing for.
  - Judge question (`internal/audit/definitions.json`) uses the same meaning as the LLM definition: business customers named on the site, empty for consumer-only businesses, and the same taxonomy names (`Mining` and `Oil & Gas` are separate so judges and detector share labels).
  - Does not count: an industry inferred from what the company sells, the company's own industry, suppliers and partners. A business serving only the public (clinic, restaurant, salon, shop, school, hotel) gets an empty list.
- `customer_names` (list, code then llm, high, medium or low): customer or client names from logo walls, case studies and text, at most 30 from code and 40 from the LLM. Only pages whose URL path has a `clients`, `client`, `customers`, `customer`, `clientes`, `case-study`, `case-studies` or `studies` segment count (`CustomerPage`); customer service, support, care, login, account, portal, area, operations and product feature pages (client management, customer experience, onboarding, retention, analytics, CRM) never do (`customerSelfServe`, 1b2); home, about and portfolio pages never do, so the list is short but precise. Confidence is the lowest of its names' rules (`customerRuleConfidence`): high for `case_study_title` and `logo_link`, medium for `logo_alt`, low for `logo_file` and `logo_label`; a list the LLM verified is high. Code in `customers_names.go`, `customers_names_clean.go`; the snippet decision in [GUIDE_PIPELINE](GUIDE_PIPELINE.md#snippet-decisions) reads the rule candidates and the body text of the same customer pages (9000 chars, short name lines first), lists the customers, and replaces the list when `--llm` runs. Without `--llm` the rule list stands and is never `null`; an empty list is `[]`.
  - Sections: on every page that passes `CustomerPage`, outside header, nav and footer, a heading or short leaf text matching trusted by, our clients or customers, clients or customers include, who we work with, used by, loved by, customers, clients, kunden, klanten, clientes, clienti, nos clients, confían en nosotros, Hebrew לקוחות (the section is the nearest ancestor holding 3 or more images without crossing a competing heading), or an element whose class or id holds `client`, `customer` or `trusted` and that itself holds 3 or more images.
  - Next block: when the label's ancestors hold no image, the next one or two sibling blocks after it are the section if they hold 3 or more images and no competing heading.
  - Logo wall: only images after the label count, a section averages at most 200 characters of text per image, and a page needs 3 or more logo candidates.
  - Skipped: headings naming partners, integrations, investors, press, as seen or featured in, awards, certifications, payments, security, testimonials, reviews or stories, or what customers say or feel (say, said, voices, love, choose, feedback, zeggen, disent, dicen, sagen, dizem, parola, témoign, avis, bewert, recensi, reseñ, opini); containers whose class or id holds those words; images inside blockquotes, testimonial, avatar, review and author blocks.
  - Per image, first hit wins: `alt` (`customer_names.logo_alt`), `title` or `aria-label` on the image or its link (`customer_names.logo_label`), file name stem with size (including `<n>px`), colour, hash, `logo`, `removebg`, `preview`, `scaled` and `cropped` tokens dropped, skipped for a `.jpg` or `.jpeg` without "logo" in the name, leading 6+ digit timestamps dropped, and kept only when the same name also appears in the page text (`customer_names.logo_file`, `matched` the file name), host of an external link outside a social and review host list (`customer_names.logo_link`, `matched` the host).
  - Case study titles on case-studies pages (card titles and story link text, case kept) shaped `How <Name> <verb> ...`, `<Name> case study` or `Case study: <Name>` (`customer_names.case_study_title`, `matched` the title). A leading "Customer story" or "Case study" label is skipped before `How`; `How <Name> helped` and `empowered` titles name the vendor, not the customer, and button text (read, view, see, watch, learn) is never a name.
  - Dropped: empty or generic alt text (logo, image, client, numbers, group, frame), alts in square brackets ("[DIR]"), profile photo and avatar alts and a first name with an initial ("Photo de profil de Marie L.", "Jill G.", `personAlt`), alt text that is a URL or file name, more than 6 words, text holding the company's own domain label, duplicates ignoring case, alt text repeating one stem with a running number ("Client Logo 1", "Client Logo 2").
  - Skipped images: a file name, or a text source, naming partners, awards, certifications, payments, reviews or testimonials, or repeating a customers heading.
  - Fails: icon grids, product tiles and staff photos inside a `client` or `customer` class pass the rules; the LLM step removes most of them.
- `company_type` (text, llm): what the company mainly sells, one of `Software & SaaS`, `Agency`, `Consulting`, `IT Services & MSP`, `Manufacturing`, `Wholesale & Distribution`, `E-commerce Store`, `Retail Store`, `D2C Brand`, `Marketplace`, `Professional Services`, `Staffing & Recruiting`, `Financial Services`, `Insurance`, `Real Estate`, `Construction & Trades`, `Healthcare Provider`, `Life Sciences & Pharma`, `Education & Training`, `Media & Publishing`, `Hospitality & Food`, `Travel & Tourism`, `Logistics & Transportation`, `Energy & Utilities`, `Agriculture`, `Nonprofit`, `Government`, `Local Services`, `Events & Entertainment`, `Other`, or `null` only when the input shows nothing about the company. Charities, associations, clubs and churches are `Nonprofit`. List in `taxonomy.go` (`CompanyTypes`).
- `icp_departments` (list, llm): departments inside customer companies that buy or use what the company sells, every one that clearly applies, including departments implied by the offering (a marketing agency gives `Marketing`, cyber security training gives `IT`). Values: `Sales`, `Marketing`, `Engineering`, `IT`, `Product`, `Design`, `Data & Analytics`, `Finance`, `HR`, `Legal`, `Operations`, `Customer Support`, `Executive`, `Procurement`. `[]` only for consumer-only businesses or when the site says nothing about business customers.
- `icp_titles` (list, llm): buyer or user roles the site says it serves (job titles, professions and persona groups), at most 8, in English and plural (`Hundeführer` gives `dog handlers`). Staff, team members, authors, testimonial quotes, organisations (businesses, companies, nonprofits) and bare words such as customers or clients do not count (`organisationTitle`). The model returns `{title, source}` per title; `source` must be found in the input, case-insensitive, and becomes the proof (`bundle.source`), else the title is dropped. Low confidence gives `[]`. `[]` when none named.
- `icp_regions` (list, llm): `North America`, `Latin America`, `Europe`, `Middle East`, `Africa`, `Asia Pacific`, `Global`. Hints: domain TLD country, site languages, `hreflang`, currencies, `hq_phone` country ([GUIDE_PIPELINE](GUIDE_PIPELINE.md#llm-hints)). `Global` only when the site says it serves customers worldwide or names customers on several continents; "international", "abroad" or a slogan is not enough.
- `is_mainly_crypto` (bool, code then llm): the crypto prefilter looks for crypto, cryptocurrency, blockchain, bitcoin, ethereum, web3, defi, nft, token sale, stablecoin, crypto mining, crypto atm (plural forms too, word-bounded) on every fetched page (`detectCryptoPrefilter`, `ScanCrypto`).
  - Zero hits: `false` (medium, method code, rule `crypto.keyword_prefilter`) and the LLM skips it.
  - With hits, the LLM decides whether crypto is the core business, including mining, ATMs, exchanges and crypto-specialist firms. Accepting crypto payments or writing about crypto is `false`.
  - `true` needs a verified quote naming a crypto word, else `false` (`requireCryptoQuote`).
  - Needs a fetched page with markdown, else it writes nothing and the LLM is asked.

## Dropped signals

Columns removed from `crawled_company_attributes`. "Idea" means never built. The signal tracker keeps the full record ([dashboard](GUIDE_DASHBOARD.md#signal-tracker)). When a signal is dropped: [0010](../decisions/0010-cut-signals-that-repeat-or-miss.md).

| Signal | Why dropped | Kept as |
|---|---|---|
| `captcha_vendors` | Crawl metadata | `antibot_vendor` on the site row |
| `login_url` | Repeats `has_login` | `has_login` evidence `url`; still an LLM hint |
| `program_types` | Repeats the program signal | `has_affiliate_referral_reseller_program` evidence |
| `community_channels`, `has_forum` | Low precision, client skipped | |
| `ios_app_id`, `android_package` | Repeat `has_mobile_app` | `has_mobile_app` evidence |
| `highest_price_currency`, `_period`, `_unit` | Currency matches the lowest card; low value | `highest_price_amount` evidence |
| `lowest_price_currency`, `_period`, `_unit` | Client skipped | `lowest_price_amount` evidence; still read to pick currency and monthly price |
| `hq_address`, `has_at_least_one_office` | QuickEnrich already holds `address1` for most companies | |
| `product_service_tags` (idea) | QuickEnrich already holds `services` | `qe_companies_15.services` |
| `has_ecommerce` | Client wants the platform, not a store guess | `is_shopify`, `is_woocommerce` |
| `is_retail` | QuickEnrich `industry` covers it; shorter LLM call | `industry`, `is_shopify`, `is_woocommerce` |
| `does_philanthropy` | Low precision from both rules and the LLM; Tom said skip | |
| `business_model_also_serves` | Low value; shorter LLM answer | |
| `military_discount` | US retail only | |
| `is_b_corp` | Too rare | `has_esg` |
| `has_faq` | No buying signal | |
| `has_cookie_consent_mechanism` | Every EU site has one | |
| `offers_bnpl`, `bnpl_vendors` | Consumer only; covered by Store Leads | |
| `browser_extensions`, `has_chrome_ext` | Too rare | |
| `has_claude_plugin` | Rare and imprecise | `has_mcp` |
| `parent_company` | Imprecise, needs AI | |
| `specialized` | Undefined in the spec; mostly `null` | |
| `has_partners_page` | No demand | Page still crawled for the program signal |
| `awards_unmatched` | Filler | `awards` |
| `claimed_locations_text` | Raw text | |
| `industry_labels` | LLM input, not an answer | Still passed to the LLM ([GUIDE_PIPELINE](GUIDE_PIPELINE.md#llm-hints)) |
| `company_sizes_of_customers`, `company_size_signals` | Client matches customers to its own company-size data | `customer_names` |
| `size_estimate`, `size_signals` | Hard to judge from a site crawl; the client uses its LinkedIn employee data | |
| `has_soc_2` | Copy of a `certs` value | `certs` = `SOC2` |
| `has_api` | Imprecise; true whenever API docs exist | `has_api_docs` |
| `has_integrations_page` | Equals non-empty `integration_names` | `integration_names` |
| `has_pricing_with_amounts` | Equals `lowest_price_amount` set | `lowest_price_amount`; still an internal finding the LLM can set or clear |
| `has_g2_reviews`, `g2_url` | Repeat of a G2 link; only unlinked badges lost | `has_reviews` |
| `g2_category` | Never built; easier to buy | |
| `listed_on_marketplaces` | Under 1% of sites | |
| `has_interactive_demo` | Imprecise | |
| `has_payg` | Too rare | |
| `has_video_content` | Too common | |
| `has_marketplace` | Imprecise; `/store` misfired | |
| `has_webinars` | Any "events" link matched; low recall | |
| `has_podcast` | Rare, no buyer evidence | |
| `has_free_subscription` | Matched trials and quotes | |
| `blog_active_90d` (idea) | Repeat | `blog_last_post_date` |
| `has_investor_page` (idea), `is_public_company` | Client has another source; imprecise | |
| `has_security_page` (idea) | Already crawled | `certs`, `has_dpa` |
| `email_hardening` (idea) | Covered | `dmarc_policy`, `email_security_gateway` |
| `dmarc_vendor` (idea) | The policy is what matters | `dmarc_policy` |
| `subdomain_vendors` (idea) | Same DNS reads | `email_senders`, `domain_verifications` |
| `hosting_provider` (idea) | CDN and host already show | |
| `blog_post_count` (idea) | Repeat | `has_blog` |
| `has_sso` | Client skipped; imprecise | |
| `is_opensource` | Client skipped; imprecise | GitHub `mcp` repos still feed `has_mcp` |
| `custom_pricing` | Client skipped | Price evidence holds card text; custom cards excluded from highest price |
| `technologies` | Client uses another tool | Wappalyzer still feeds `has_chat`, `has_booking_calendar`, `has_newsletter`, `is_shopify`, `is_woocommerce`, `ad_pixels` |
| `open_jobs_count` (idea) | Client has another source | `has_careers_page`, `ats_vendor` |
| `founded_year` (idea) | Client has another source | |
| `company_status` (idea) | Client found LinkedIn data junk | |
| `sales_motion` (idea) | Client uses job titles and contacts | `offers_demo`, `has_free_trial` |
| `sells_to_government` (idea) | Client derives it from customer industries | |
| `case_study_count` (idea) | Client skipped | `has_case_studies` |
| `executive_changes`, `new_locations`, `tech_changes`, `quote_cta`, `service_areas`, `is_franchise`, `has_status_page`, `has_uptime_guarantee`, `has_solution_pages`, `is_downloadable`, `is_multi_product`, `data_residency` (ideas) | Client skipped | |
| `named_team_count` (idea) | Needs an EU and UK privacy basis | |
| `is_d2c`, `is_marketplace` (ideas) | Business model values | `business_model` = `D2C`, `Marketplace` |
| `is_mbe`, `is_wosb` | Folded into one list | `ownership_certs` |
| `has_google_maps_reviews` | Imprecise: map embeds and directions links are not reviews | `has_google_reviews` (widgets and review links only) |
| `number_of_locations` | QuickEnrich already has it; rules were weak | If revived: sitemap locator pages only, restore the stated-count phrase, test an Overture Maps Places join |

## Deviations from the spec

Deliberate departures from [the spec](../reference/quickenrich-crawl-spec.md). Record every new one here.

### Crawl

| Area | Spec | Code |
|---|---|---|
| Unrelated redirects (3.2) | Continue on final domain for `other_domain` | Continue only if the input name is in the final host, path, title, `og:site_name`, `application-name` or h1, the final name is in the input name, or the final page links back. Else `redirected_unrelated`, `is_live = false`, recrawl in 30 days. Unlinked rebrands stop too (`relatedRedirect`, `internal/crawl/redirect.go`). A final URL on a link-in-bio host (`linktr.ee`, `linkin.bio`, `lnk.bio`, `beacons.ai`, `bio.link`, `taplink.cc`, `campsite.bio`, `linkpop.com`, `solo.to`, `hoo.be`) is always `redirected_unrelated` (rule `live.link_in_bio`), including an input that is itself such a page (`linkInBioHost`) |
| Shared-platform redirects (3.2) | Continue on the final domain | A redirect to a link-in-bio host such as `linktr.ee` is `redirected_unrelated`; a domain marketplace such as `expireddomains.com` is parked |
| Parking host | `godaddy.com/domainsearch` | Also `forsale.godaddy.com` |
| Optional fetches (4.4) | 2 retries with Retry-After | One attempt (`request`, `internal/crawl/request.go`) |
| Retry waits (4.4) | 5 s, 30 s, honour Retry-After | Capped at `PAGELODE_RETRY_WAIT_MAX` (5 s) |
| Retry breaker | None | After one page exhausts retries, later requests to that site get one attempt |
| Sitemaps (4.1) | 5,000 URLs, no file or time cap | 10 files, page sitemaps first; none started after 15 s; an index stops after 2 failures. Unread URLs are missing from `crawl_links` |
| Site deadline | Per page only | `PAGELODE_SITE_TIMEOUT` (90 s) per site |

### Page selection

| Area | Spec | Code |
|---|---|---|
| URL keywords | Keyword match | Whole tokens in the first two path segments; under `/blog`, `/news`, `/resources`, `/events`, `/docs` segment 2 must be the keyword alone |
| Products children | Keyword match | Up to 5, also from the Products dropdown or `/products`, `/solutions`, `/platform`, `/features` |
| Trust, security, legal (7) | 12th type | Security, trust, compliance ranked over dpa, legal, privacy |
| Reviews and news pages (4.2) | Not a page type | `reviews_testimonials` (reviews, testimonials, customer reviews, Kundenstimmen, recensioni, opiniones, depoimentos, recensies, omdömen and similar) and `news_press` (news, press, newsroom, press releases, in the news, Aktuelles, Presse, actualités, noticias, prensa, nieuws, notizie, nyheter): one page each, no probes, because review widgets, testimonials and press items sit on those pages (1i2) |
| Case-studies keywords (4.2) | Spec list | Plus portfolio, projects, our projects, references and German, French, Spanish, Dutch and Portuguese equivalents |
| Page-type validation (5.2, 5.8, 5.9) | Discovered pages count | Partners, integrations, case studies must pass `internal/detect/pagetype.go` |

### Detection rules

| Signal | Spec | Code |
|---|---|---|
| `is_saas` (5.10) | LLM | Rule: `has_login` plus free trial, API docs, comparison pages or demo |
| `business_model` (5.10) | B2B, B2C, B2B2C | Plus `D2C`, `Marketplace` |
| `has_blog` feeds (5.2) | RSS link is strong | Needs 2 or more dated items or a header, nav or footer blog link; comment and shop feeds ignored |
| `has_newsletter` forms (5.2) | Single-email English form | Up to 2 extra fields, formless email inputs, 10 more languages, vendor forms and embeds, subscribe form actions, newsletter signup page links |
| `has_login` links (5.1) | Header or nav, English | Plus other languages, footers, repeated body menus, login paths or subdomains in non-sitemap links (medium) |
| `has_booking_calendar` (5.3) | Scheduler vendors | Plus booking link text (medium) |
| `has_testimonials` (5.4) | Plain quotes | `blockquote` needs attribution; widget vendors added |
| `awards` (5.3) | A 20-name dictionary; a year captured when present | Tom's list of 1,286 named awards added; a year is required in page text; every value is high confidence; no LLM fallback |
| `has_case_studies` (5.8) | Page found and 2 or more story cards | Also a "Case studies" or "Success stories" heading followed by 2 or more distinct subheadings; `/portfolio/` is not a story root |
| `customer_names` (5.8) | Customer names and logo alts feed `industries_of_customers` | Names only from client, customer and case study pages; home page logo walls never count (Tom) |
| `integration_names` (4.1 Integrations) | `apps` paths count as integrations pages | Source pages whose path holds `apps` or that name system integration are skipped (Tom) |
| `has_api_docs`, `has_knowledge_base`, `has_dpa`, `has_affiliate_referral_reseller_program` (5.2, 5.9) | Looser | Tightened as described under each attribute |
| `has_affiliate_referral_reseller_program` (5.2) | Anchors and partners page text count as medium | Only high proofs count: own paths, network links, partner-tool assets |
| `has_youtube_channel` | Organization JSON-LD `sameAs` | Any JSON-LD `sameAs` |
| B Corp | `is_b_corp` | `has_esg` true (medium) |
| `ownership_certs` | MBE, WOSB booleans (5.9) | One list; method always text |
| Wappalyzer | Not mentioned | Hits count for chat, booking, newsletter, store platforms, ad pixels |
| No pricing page (5.6) | Booleans `false` | `has_subscriptions` is `null` if the selected pricing page failed; can be true from subscription apps elsewhere |
| LLM classification (5.10) | `business_model`, `industries_of_customers`, `company_sizes_of_customers`, AI flags | No `company_sizes_of_customers`; plus `company_type`, `icp_departments`, `icp_titles`, `icp_regions`, `is_mainly_crypto` |
| LLM overrides (5.10) | Classification only | Snippet decisions can replace rule values for booking, testimonials, subscriptions, prices, certs and customer names |

### Output

| Area | Spec | Code |
|---|---|---|
| Source pages for `false` (6) | None per attribute | `requiredPages`, `internal/detect/assemble.go` |
| Evidence (2.4) | `{url, snippet or selector}`, required for `true` | Plus `rule`, `matched`, `source_url`, `source_page_type`, `region`; every `null` has a `null_reason` row |
| Debug flags (1) | Copied to the attribute table | Only `is_live`, `final_domain`, `is_parked_domain`; no `captcha_vendors` |

### Columns added beyond the spec

| Columns | Source |
|---|---|
| `ad_pixels` | Buyer research |
| `ad_library_ads` | Buyer request (Mitchell Keller) |
| `domain_age` | Buyer request (Mitchell Keller) |
| `has_google_reviews` | Client (replaces spec `has_google_maps_reviews`) |
| `site_languages`, `has_academy`, `email_provider`, `email_security_gateway`, `email_senders`, `dmarc_policy`, `domain_verifications`, `dns_provider` | Client |
| `website_gaps` | Buyer research, client kept |
| `last_website_update`, `support_channels` | Buyer feedback |
| `has_newsroom`, `has_comparison_pages`, `competitor_names`, `has_persona_pages` | Client `thinking` list |
| `company_type`, `icp_departments`, `icp_titles`, `icp_regions`, `is_mainly_crypto` | Client, asked in the same LLM classification call |

Every cut spec column is under [Dropped signals](#dropped-signals).

### Added commands

- `quickenrich-audit`: spec 1.1 step 5 wants 200 hand-labelled sites and per-attribute precision. The audit does that plus AI judges, recall, crawl-miss and regression checks ([GUIDE_AUDIT](GUIDE_AUDIT.md)).

### Optional modes, off by default

| Setting | Departure |
|---|---|
| `PAGELODE_RENDER=never` | Skips renders required by spec 3 and 4.4; `has_js_rendering` is `null` where a render was wanted; rendered-only content is missing until `--recrawl render_skipped` |
| `PAGELODE_PRICING_RENDER=auto` | Keeps static-looking plain-HTTP Pricing (4.5); toggle variants only if a control is found |
| `PAGELODE_SITEMAP=fallback` | No sitemap rows in `crawl_links` when home links match every type |
| `PAGELODE_PROBES=off` | No common-path probes |
| `PAGELODE_LINKS=relevant` | A subset of `crawl_links` (spec 2 wants all) |

### Not covered

- Warehouse: output is files per run; the HTTP API batch queue is the job queue (parity C3).
- SEC and SBA/SAM.gov lookups, and the spec's `g2_category`.
