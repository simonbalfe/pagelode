---
type: Reference
title: Domain checks
description: How pagelode check and POST /check triage a domain as live, dead, parked, placeholder, blocked, or redirected, and detect Cloudflare, anti-bot vendors, JavaScript rendering, language, English versions, and technologies.
tags: [check, triage, parking, antibot, tech, cli, api]
sources:
  - resource: ../pkg/site/
    title: Domain triage package
  - resource: ../pkg/tech/
    title: Technology detection package
  - resource: ../internal/cli/check.go
    title: CLI check command
  - resource: ../internal/api/check.go
    title: API check handler
generated: { by: human:simon, at: 2026-10-28T12:00:00Z }
---
# Domain checks

`pagelode check` and `POST /check` answer "is there a real website on this domain, and what is in front of it?" from the home page alone. Flags are listed in the [CLI reference](cli.md#pagelode-check).

```sh
pagelode check example.com
pagelode check --tech --json example.com
pagelode check --english --no-render example.de
```

```text
status:       parked (hugedomains)
http:         200
final url:    https://www.hugedomains.com/domain_profile.cfm?d=getfreshoffers.com
redirect:     other_domain
cloudflare:   yes
evidence:     parked: redirected to parking host www.hugedomains.com
```

## How it checks

1. **DNS and variants.** It loads the home page over browser-like HTTP through the normal [fetch waterfall](architecture.md), trying `https://<host>`, then the `www` or bare twin, then `http://<host>`. A URL with a path is tried first. With the DNS pre-check enabled (`PAGELODE_DNS_CONCURRENCY` above 0, see [configuration](configuration.md)), a host without DNS records is reported `dead` without a request, and the addresses and name servers are reported.
2. **Render only when needed.** The plain page is rendered in the browser service only when it has fewer than 300 words, an empty `#root`, `#app`, or `#__next` mount node, a `<noscript>` JavaScript warning, or a bot challenge. `--no-render` (`noRender`) never renders.
3. **Signals.** The final page (rendered when that succeeded without a challenge) is checked for a challenge, parking, a placeholder, and an unrelated redirect, in that order.

| Status | Meaning |
|---|---|
| `live` | HTTP 2xx HTML page with at least 50 words that is none of the below |
| `dead` | No DNS records, no response on any variant, a final 4xx or 5xx without a bot challenge, a non-HTML home page, or fewer than 50 words |
| `parked` | A redirect to a parking or domain-sale host (Sedo, ParkingCrew, Bodis, Above, Dan, Afternic, HugeDomains, `forsale.godaddy.com`, GoDaddy domain search, Undeveloped), parking name servers, or parking text such as "this domain is for sale" |
| `placeholder` | A web server default page (nginx, Apache, IIS, cPanel, Plesk, LiteSpeed), a "coming soon" or "under construction" page, or a directory listing; `placeholder` names which |
| `blocked` | A bot challenge or WAF block page still shows after rendering |
| `redirected_unrelated` | The home page redirects to another registered domain that does not mention the input's name in its host, path, title, `og:site_name`, `application-name`, or first `h1`, and does not link back |

`redirectType` is `none`, `same_site` (scheme or `www` change only), `same_domain_path` (another subdomain or a path on the same registered domain), or `other_domain`. `redirectChain` lists the plain HTTP hops.

`cloudflare` is true for Cloudflare name servers, a `server: cloudflare`, `cf-ray`, or `cf-cache-status` header, a `__cf_bm`, `cf_clearance`, or `__cflb` cookie, or, failing those, a `/cdn-cgi/` path in the HTML.

`antibot.vendor` names the first bot-management signal: a challenge (Cloudflare, DataDome, Akamai, Imperva, Sucuri, AWS WAF block pages, captcha interstitials), a header (`cf-mitigated`, `x-datadome`, `x-iinfo`, `x-kpsdk-*`, `x-amzn-waf-*`, `x-sucuri-id`), a cookie (`_abck`, `bm_sz`, `_px*`, `datadome`, `incap_ses_*`, `visid_incap_*`, `aws-waf-token`), or a challenge script in the HTML.

`jsRendering` is true when the plain page had under 30% of the rendered page's words, or under 100 words against more than 300 rendered. It is false when the plain page needed no render, and omitted when that could not be decided (render skipped, failed, or challenged).

`language` comes from `<html lang>`, else from the visible text when it has at least 20 words. With `--english` (`english`), a live non-English site is searched for its English version: `hreflang="en*"` alternates, then `x-default`, then `/en/`. The first that loads with HTTP 200, is not a soft 404, differs from the home page, and reads as English is reported as `englishUrl`.

Every decision adds an `evidence` entry (`signal`, `detail`), such as `parked: redirected to parking host www.hugedomains.com` or `live: HTTP 200, 1705 words`.

## Technology detection

`--tech` on `check` and on `extract` (`tech` in either request) adds a `tech` array. Each entry has a `name`, a generic `category`, a `confidence` (`high` or `medium`), and the `evidence` that matched. Findings come from three sources, deduplicated by name and category:

- **Wappalyzer fingerprints** ([wappalyzergo](https://github.com/projectdiscovery/wappalyzergo)) over the HTML, headers, and cookie names: CMS, frameworks, analytics, tag managers, CDNs, and more. The category is the first Wappalyzer category in snake case, such as `tag_managers`, with live chat, cookie compliance, ecommerce, buy now pay later, appointment scheduling, video players, and CDN mapped to the categories below. Wappalyzer's bot-management entries are filed under `antibot`.
- **Widget signatures** matched against script hosts, tag attributes, and inline scripts, anchored at word boundaries so `theresy.com` does not match Resy: `chat` (Intercom, Drift, HubSpot, Zendesk, LiveChat, tawk.to, Crisp, Tidio, Freshchat, Qualified, Olark, Gorgias, Ada, LivePerson, Salesforce, Front), `cookie_consent` (OneTrust, Cookiebot, TrustArc, Osano, Usercentrics, Didomi, Quantcast Choice, CookieYes, Termly, iubenda, Complianz, Klaro, Google Consent Mode), `ecommerce`, `bnpl`, `booking`, and `video`.
- **Protection signals**: `cdn` (Cloudflare), `antibot` (the headers, cookies, and HTML markers above), and `captcha` (Turnstile, hCaptcha, reCAPTCHA Enterprise, v3, or v2).

```json
{ "name": "Cloudflare", "category": "cdn", "confidence": "high", "evidence": "wappalyzer: Cloudflare (CDN)" }
```

`extract --tech` detects on the page the extraction already loaded, so it costs no extra request. `check --tech` uses the rendered HTML when the page was rendered, with the plain response's headers and cookies.

## API

`POST /check` takes `{"url", "tech", "english", "noRender", "blockAssets"}` and returns the report as JSON. It shares the extraction limiter and `PAGELODE_REQUEST_TIMEOUT`: a full queue returns `429` with `Retry-After: 1`, a timeout `408`, and an invalid URL `400`. Every site status, including `dead`, returns `200`.

```sh
curl -sS http://localhost:8083/check \
  -H 'content-type: application/json' \
  -d '{"url":"sharpist.com","tech":true}'
```

```json
{
  "input": "sharpist.com",
  "finalUrl": "https://www.sharpist.com/",
  "finalDomain": "sharpist.com",
  "status": "live",
  "httpStatus": 200,
  "redirectType": "same_site",
  "redirectChain": ["https://sharpist.com", "https://www.sharpist.com/"],
  "cloudflare": true,
  "jsRendering": false,
  "language": "en",
  "nameServers": ["hydrogen.ns.hetzner.com", "oxygen.ns.hetzner.com", "helium.ns.hetzner.de"],
  "addresses": ["198.202.211.1"],
  "tech": [{ "name": "Cloudflare", "category": "cdn", "confidence": "high", "evidence": "wappalyzer: Cloudflare (CDN)" }],
  "evidence": [{ "signal": "live", "detail": "HTTP 200, 1705 words" }]
}
```

`parked` (`{vendor, evidence}`), `placeholder`, `antibot` (`{vendor}`), `englishUrl`, and `tech` appear only when set.
