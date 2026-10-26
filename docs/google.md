---
type: Reference
title: Google search
description: How pagelode google mints browser cookies, pools and replays them over HTTP, parses results and AI Overviews, plus no-browser research findings.
tags: [google, search, cookies, proxies]
sources:
  - resource: ../pkg/google/
    title: Google search package
  - resource: ../internal/cli/google.go
    title: google CLI
  - resource: ../internal/cli/google_pool.go
    title: Google cookie pool CLI
  - resource: ../internal/api/google.go
    title: Google HTTP handler
  - resource: https://github.com/simonbalfe/google-nokia-search
    title: google-nokia-search, the basic-page search tool
generated: { by: human:simon, at: 2026-10-26T04:26:53Z }
---
# Google search

`pagelode google` returns Google's organic results, and the AI Overview when you ask for it, at the cost of one plain HTTP request per search. This page explains how.

```sh
pagelode google best coffee london
pagelode google --ai-overview why is the sky blue
pagelode google --json --ai-overview 'how do tides work'
curl -sS localhost:8083/google -H 'content-type: application/json' -d '{"query":"how do tides work","aiOverview":true}'
```

## 1. Plain HTTP gets a wall

Ask Google for `/search` with a Chrome-like HTTP client and you get a page saying JavaScript is required. Run the same search in a real browser and you get results, because Google's JavaScript upgrades the `__Secure-ENID` cookie. That upgraded cookie is the only thing the next request needs: replayed over plain HTTP from the same IP, it gets real results ([measurements](browser-service.md#google-which-cookie-the-replay-needs)).

So the browser is used to **mint** cookies, and searches **replay** them.

## 2. Minting a cookie

A mint is one Google search in the browser service, on a fresh browser identity that is deleted afterwards, so every mint produces a new cookie. PageLode keeps the session it ends with: the cookies, Chrome's request headers, and the exact proxy URL.

- With `PAGELODE_PROXY_URL` containing a `{session}` placeholder, each mint gets its own proxy session, and so its own exit IP.
- A mint that lands on an IP Google has already flagged gets `/sorry` and the next mint tries a new session. A plain HTTP request cannot spot these IPs in advance: it caught only 3 of 30 in testing.
- Headless Chrome works: the browser service launches it with its normal, non-`HeadlessChrome` user agent.

## 3. The pool

Minted cookies go into a pool, stored in the `pagelode.google_cookies` table when `PAGELODE_DATABASE_URL` is set (in memory otherwise, so a one-shot CLI call always mints). Each cookie serves 40 searches (`PAGELODE_GOOGLE_COOKIE_SEARCHES`), counting the one that minted it, because in testing the first cookies stopped working on their 41st search, at any pace.

Stock the pool ahead of time so searches never wait for a browser:

```sh
pagelode google --fill-pool 1000
```

A process uses only the cookies that match its own setup: proxied cookies when `PAGELODE_PROXY_URL` is set, direct ones when it is not, since a cookie only works from the IP that minted it.

## 4. A search

```mermaid
flowchart LR
    Q[query] --> T{cookie in pool?}
    T -- yes --> R[replay over HTTP through the cookie's proxy]
    T -- no --> M[mint in the browser] --> P
    R --> P[parse results, and the AI Overview if asked]
    R -- "wall or /sorry" --> T
    P --> G[resolve google.com/goto links]
```

The search takes the least-used cookie and replays it. Without `--ai-overview` it asks for the web-only results page (`udm=14`), which is a third smaller. If the replay fails, PageLode tries up to three cookies before minting a new one.

## 5. Reading the page

- **Results** are the links under `#rso` that have an `<h3>` title, in page order, skipping Google's own links and duplicates. The snippet comes from the result's `[data-sncf]` text.
- **The AI Overview** is the block around the `AI Overview` heading. Google only renders its first sections; the rest arrives as HTML inside inline `jsl.dh(…)` scripts, which PageLode fills in itself. Labels, buttons, images, citation chips and the disclaimer are removed, the citations become a `sources` list, and the rest is converted to Markdown.
- **Links** in both point at opaque `google.com/goto?url=…` redirects. PageLode follows them all over one connection through the search's proxy, without the Google cookie, so they do not use up the cookie's searches. A link that fails to resolve keeps its goto URL.

Pages are requested with `hl=en`, since the labels PageLode looks for are English.

## 6. When Google pushes back

Google refuses in two different ways, and they mean different things:

| Answer | Means | PageLode |
|---|---|---|
| JavaScript wall | this cookie is used up | retires the cookie, tries the next |
| `/sorry` (HTTP 429) | this IP is rate-limited | with a proxy: retires that cookie, tries the next. Without one: fails the search and keeps every cookie, because they all share the blocked IP |

From a single IP, Google answered `/sorry` after a few hundred mints in quick succession. Proxies avoid that by giving every cookie its own IP.

## 7. Scale and cost

Measured with Evomi mobile proxies; [details](browser-service.md#google-cookie-pool-measurements).

| | Figure |
|---|---|
| Mint | about 31 a minute with 12 workers; 43% of attempts succeeded, the rest landed on IPs Google had already flagged |
| Replay success | 77% per attempt (100 at once, no retries); failures were IP-level (`/sorry`, proxy errors), never a rejected cookie |
| Replay speed | 12.6 searches per second at 100 at once; p50 1.5 s |
| Traffic | about 245 KB per results page on the wire, 162 KB web-only; about 1.2 MB per minted cookie |
| Cost | estimated $0.60 (web-only) to $0.85 (with AI Overview) per 1,000 successful searches at $2.20/GB mobile, against $0.30–$1.00 at Serper; not yet measured end to end |

Residential IPs did not work: 30 of 31 mints through Evomi core residential got `/sorry`. How long a cookie keeps working before its proxy IP rotates away has not been measured.

## 8. Without a browser

Findings only; `pagelode google` uses neither route yet.

### Basic page for old phones: no token needed

Google sends a no-JavaScript results page to old feature phones, with no wall and no cookie upgrade. One plain HTTP request with a Nokia user agent gets results:

```http
GET /search?q=how+do+tides+work&sca_esv=1&hl=en&ie=utf8&oe=utf8
User-Agent: Nokia6230i/2.0 (03.80) Profile/MIDP-2.0 Configuration/CLDC-1.1
Accept: */*
Cookie: CONSENT=YES+
```

Measured through fresh Evomi mobile IPs, one request each, no cookie from Google:

| Client | User agent | Result |
|---|---|---|
| `curl` | one of `Nokia6230i`, `Nokia7610`, `NokiaN72`, picked at random per request | 6 of 10 got results, 4 got `/sorry`; `NokiaN72` is refused, see below |
| tls-client, Chrome 103 profile | `Nokia6230i` | 10 of 10 got results |
| tls-client, Chrome 152 profile | `Nokia6230i` | 9 of 10 got results, 1 got `/sorry` |
| `curl --compressed` | `Nokia6230i` | 5 of 5 got results |

[google-nokia-search](https://github.com/simonbalfe/google-nokia-search) is a standalone version of this route. Each attempt is a tls-client request with the Chrome 103 profile over HTTP/1.1, a rotating phone user agent with that family's headers, and a new proxy session, so a new exit IP. It keeps 3 attempts in flight and returns the first valid results page. Any `/sorry`, non-200 answer, proxy error, timeout (15 s), or unparseable page is replaced by a new attempt, up to 40 attempts or 2 minutes. It prints the results as JSON; `-batch` runs a file of queries with pacing, and `-trace` logs every attempt.

With `EVOMI_API_KEY` set, it reads the account's Evomi mobile proxy credentials from the Evomi API and builds the rotating proxy itself. `PROXY_URL` with a `{session}` placeholder overrides that for any other provider, and several space-separated proxy URLs are picked at random per attempt. It refuses to run without one of the two, since a single IP cannot rotate.

```sh
go run github.com/simonbalfe/google-nokia-search@latest how do tides work
go run github.com/simonbalfe/google-nokia-search@latest -country US -start 10 how do tides work
PROXY_URL='http://user:pass_session-{session}@host:port' go run github.com/simonbalfe/google-nokia-search@latest how do tides work
```

On 26 October 2026 through Evomi mobile GB, 30 different queries run 6 at a time all returned 8–10 results in about 1 s each. 3 attempts out of 93 failed on a proxy 503 and were replaced. A probe of each user agent on 3 fresh mobile IPs found the IP-level failures (a `/sorry` 302, a proxy timeout) on any user agent, and `SonyEricssonK800i` answered 403 on all 3 IPs.

The user agent was then picked with a paired test with the script's own client: 30 fresh mobile IPs in GB and 30 in US, each trying all 9 remaining working user agents in turn. All 540 requests returned results, so none of them is better than another. The script uses `Nokia6230i`, which has the longest record: it was the control in every earlier run, and Google accepts the bare model name with any version suffix.

#### Which IPs work, and what they cost

All on 26 October 2026 with the script above. "Single" is one request on one fresh IP with no retry, so it measures how often Google blocks an IP. "Full" is the script as shipped.

| IP source | Test | Result |
|---|---|---|
| Evomi mobile, GB | 20 single | 18 results, 2 `/sorry` |
| Evomi core residential, GB | 170 single; 50 full | 163 results (96%); 50 of 50 |
| Evomi core residential, US | 20 single | 18 results, 2 `/sorry` |
| Evomi core residential, any country | 50 single; 20 full | 44 results (88%); 20 of 20 |
| Evomi premium residential, datacenter | – | 402, no balance; not tested |

Residential works as well as mobile once the script retries, at $0.49–0.99/GB against $2.20/GB. Pinning the country in the proxy password (`_country-GB`) did better than any country. A search is about 10.6 KB per attempt on the wire (4.6 MB billed over about 430 attempts, from Evomi's balance, which lags by about a minute), so about 32 KB per search with 3 attempts racing: roughly $0.016 per 1,000 searches at $0.49/GB and $0.032 at $0.99/GB. `-parallel 1` would cut that to about a third, at the price of slower retries.

#### Datacenter IPv6 ranges: the same trick from many /64s

A friend who scrapes Google for clients rotates through a leased IPv6 /48 (about $20–25/month) and claims millions of searches a day per range. We tried it. Linux sends from any address of a range routed to the host with `sysctl net.ipv6.ip_nonlocal_bind=1` and `ip -6 route add local <prefix> dev lo`; the `-ipv6 <prefix>` flag in [google-nokia-search](https://github.com/simonbalfe/google-nokia-search) then binds each attempt to a random address in the prefix.

| Setup | Result |
|---|---|
| Hetzner cx23, its own /64, rotating addresses | 40 of 40 results; one fixed address 40 of 40; the server's IPv4 40 of 40 |
| Same /64, burst of 300 searches in 10 s, 10 at once | 144 results (the first `/sorry` came at about the 138th search to finish), then every address in the /64 was refused |
| Same /64 at 1 search a second | 66 results, `/sorry` from the 67th; still blocked after a 90 s pause |
| AdvinServers Nuremberg, routed /48 (`2602:fb54:1921::/48`), 300 searches, 20 at once | 300 of 300, 43 a second |
| Same /48, 3,000 searches, 100 at once | 2,862 of 3,000 (95.4%) |
| Same /48, 200 at once, each failed search retried on 5 new addresses | 1,643 of 1,643 attempts got `/sorry` in 25 s, about 65 a second |

- **Google blocks the whole /64, not the address.** Random addresses inside a blocked /64 are all refused.
- **The block spread past the /48.** After the 200-at-once run the server's own address in a different /48 (`2602:fb54:1800::122`) and its IPv4 were refused too, which suggests Google was judging Advin's network or the server, not one /48. This is one run.
- **Blocks cleared in about 5–7 minutes.** Checking every 2 minutes after the 200-at-once run: the /48 returned 1 of 3, then 3 of 3, then 3 of 3 results; the other /48's address and the IPv4 followed (the IPv4 answered 403 in the last round, not explained).
- **Instant retries on new addresses made the block worse.** About 6,000 results came back in 2 minutes before it; the retry storm at 65 requests a second ended it.
- **No scraper confirmed it.** About 15 Reddit threads, read through the CreatorCrawl CLI on 26 October 2026, hold no report of IPv6 rotation working for Google. Commenters use residential or mobile proxies, pace requests, keep sticky IPs rather than rotating on the first captcha, plan for captchas, or buy a SERP API (about $0.60–10 per 1,000 searches). An r/Jio thread says IPv6 prefixes shared by many customers cause captchas, the same prefix-level judgement. Many provider recommendations in those threads are ads.
- **Free /48 and /56 sources were unreliable.** Hurricane Electric refused the Hetzner endpoint ("This network is restricted"), and through a home connection gave only a /64, with TCP failing through a macOS `gif` tunnel. Route64's WireGuard tunnel worked from Hetzner (Google returned 10 results through it), but its /56 was never found in the portal. BuyVM, which includes a /48, was out of stock; AdvinServers routes a /48 to each Nuremberg server by default ($8/month for 4 vCPU and 8 GB).

What was not measured: the rate one /48 can hold for hours, how long a full block lasts, and whether a different provider's /48 behaves better. Cost per 1,000 searches on a /48 is just the server, since traffic is not billed, but this was not run long enough to price.

#### At volume: the wall

Measured on 26 October 2026 with google-nokia-search's `-batch` mode, through Evomi core residential (GB) unless noted, 50 queries at once (about 50–75 searches a second), every attempt on a new residential IP. Both Evomi and DataImpulse were confirmed to give a new IP per session (19 of 19 and 10 of 10 unique) and the same IP for a repeated session ID.

| Run | Searches with results before Google blocked everything | Note |
|---|---|---|
| 1 user agent (`Nokia6230i`) | about 2,500 in about 60 s | then 50–60% of searches failed after 40 attempts; `Nokia6230i` stayed blocked on every IP while other user agents worked 8 of 8 |
| 9 user agents, resting on | 3,167 in about 55 s | all 7 still-healthy user agents crossed the block threshold within 11 s of each other |
| 2 user agents | 2,533 in 48 s | |
| 49 user agents (44 Samsung `GT-` models) | 4,606 in 2 minutes, 5,570 in total | |
| 49 user agents, no resting | 6,400 with results, 479 failed | after the wall, 15–20 attempts per search and under 2 searches a second |
| Bursts of 2,000, 90 s pause | 2,000 of 2,000 in 27–40 s, 0 failed | measured for one burst at a time; would give about 1.3 million searches a day if every burst holds |
| Bursts of 2,000, 15 s pause | first burst clean, second blocked at once | 15 s is too short |
| Evomi and DataImpulse mixed per attempt | about 1,100, both providers dropped in the same 15 s window | not per pool |
| 1,000 queries at once (about 3,000 connections) | 48 in the first 15 s, right after a wall | concurrency spends the allowance faster; the machine was idle at about 1% CPU |

- **The wall is about 1,000–5,000 searches at full speed, and it shrank through the session** (about 5,000 early, about 1,100 late), like the IPv6 /64 that stayed blocked longer after repeat blocks.
- **It is not the user agent, the proxy pool, or the Go TLS stack alone.** Right after a wall, DataImpulse IPs that had never sent a search were blocked on 16 of 20 attempts, Samsung model names never used before were blocked as often as heavily used ones (4 of 10 results each), and `curl` was blocked as often as tls-client. Google appears to block the request pattern as a whole for a while. Whether the shared factor is the fingerprint or the query pattern (numbered, templated queries) is open.
- **IP spread is not the limit.** 300 sessions per provider gave 208 of 208 unique Evomi IPs in 206 /24s and 24 networks, and 284 of 284 unique DataImpulse IPs in 273 /24s and 35 networks. The two pools shared 1 IP and 5 /24s, but the same mix of UK home ISPs: Virgin Media, BT, Sky, Vodafone and TalkTalk carry about 75% of each. Evomi failed to connect on 31% of sessions at 30 at once, DataImpulse on 5%.
- **User agents:** Google accepts any `SAMSUNG-GT-` model name, real or made up (42 of 42 new models accepted, 83% of Google's answers were results), so the supply is effectively unlimited. Nokia is limited to four models, and a blocked Nokia stays blocked with any firmware version, so Google blocks by device name.
- **Recovery** took under 2 minutes after the first wall and longer after repeated walls. Retrying through a wall costs about 5 times the data per search (about 84 KB per success against about 32 KB).
- **Cost seen:** Evomi billed about 29 KB per search under the wall, and about 47 KB per search at 4.4 attempts.

#### Failures and the fingerprint

After the runs above, the request was changed to look more like a real phone: HTTP/1.1 instead of Chrome's HTTP/2, the `Accept`, `Accept-Charset`, `Accept-Language` and `x-wap-profile` headers each family sent, `Host` first, and query parameters without the made-up `sca_esv=1`, in varying order (checked on the wire with tls.peet.ws). The wall did not clearly move: 2,000 then 2,196 searches in a row, then blocked.

The last error of each failed search across these runs was `HTTP 403` 687 times (this only appeared after the fingerprint change, cause unknown), `/sorry` 513 times, a proxy gateway timeout 260 times (Evomi port 1000 and DataImpulse port 823 under heavy load), and every user agent resting 31 times. `-trace attempts.jsonl` now writes one JSON line per attempt (time, query, device, proxy, outcome, HTTP status, bytes, latency, and page text for 403s) for analysis in DuckDB; it has not been run yet.

#### Fingerprint tooling

| Layer | Repository | Use |
|---|---|---|
| TLS and HTTP/2 | [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client) (Go, used here) | Preset browser profiles, custom ClientHello, random extension order |
| TLS | [refraction-networking/utls](https://github.com/refraction-networking/utls) (Go) | Low-level custom handshakes; tls-client builds on it |
| TLS and HTTP/2 | [lexiforest/curl_cffi](https://github.com/lexiforest/curl_cffi) / curl-impersonate (Python, C) | Byte-exact Chrome, Firefox and Safari; custom `ja3=` and `akamai=` fingerprints |
| TLS and HTTP/2 | [0x676e67/wreq](https://github.com/0x676e67/wreq) (Rust, Python bindings) | Customisable TLS, JA3/JA4 and HTTP/2 signatures |
| Headers and browser properties | [apify/fingerprint-suite](https://github.com/apify/fingerprint-suite) (Node), [daijro/browserforge](https://github.com/daijro/browserforge) (Python port) | Consistent sets generated from real traffic statistics |

fingerprint-suite generates two layers. `header-generator` gives `User-Agent`, `sec-ch-ua*` client hints, `Accept*`, `Sec-Fetch-*`, `Upgrade-Insecure-Requests`, per-browser header order, and HTTP/1 or HTTP/2 variants. `fingerprint-generator` adds the JavaScript-visible properties for a real browser, injected through Playwright or Puppeteer by `fingerprint-injector`: navigator (platform, languages, `hardwareConcurrency`, `deviceMemory`, `userAgentData`, `maxTouchPoints`, `webdriver`), screen and window sizes and pixel ratio, WebGL vendor and renderer, audio and video codecs, media devices, plugins, battery and fonts. It is filtered by browser and version, operating system, desktop or mobile, locale and screen size. It does not cover the TLS or HTTP/2 layer, and it has no feature-phone data, so it fits the browser-minted cookie route (§2) rather than the basic page, where a modern fingerprint would get the JavaScript wall.

#### Which user agents work

80 user agents were tried through tls-client with the Chrome 152 profile, 5 fresh IPs each, with `Nokia6230i` as the control in each run. Google answers a user agent in one of four ways, and the answer is the same on all 5 IPs:

| Answer | Meaning | Examples |
|---|---|---|
| Results (basic page) | allowed | see below |
| 200, "Update your browser" (2.3 KB) | recognised, not supported | other Nokia models (`Nokia6300`, `Nokia6233`, `NokiaN95`, `Nokia311`), Motorola RAZR, BlackBerry 8800, LG, Siemens, Windows CE IE, webOS TouchPad, PSP |
| 403 Forbidden | blocked by name | `Browser/NetFront/3.3` strings, Opera 8.65 on Windows CE (the old SearXNG trick), old Android, Kindle, Nintendo DSi |
| `/sorry` | treated as a bot | `NokiaN72`, Opera Mini, KaiOS, Lynx, w3m, Links, ELinks, Dillo, NetSurf, old desktop IE and Firefox, `curl`, `Wget` |

Google matches the device name, not the full string:

- **Nokia: a fixed list of models.** `Nokia6230i`, `Nokia6230`, `Nokia6280` and `Nokia7610` work with any version and suffix, even the bare `Nokia6230i`. Other real models and made-up ones (`Nokia1234`) get "Update your browser".
- **Samsung: any `SAMSUNG-GT-` model.** `GT-E1200`, `GT-E1080`, `GT-C3300K`, `GT-E2121B` and the made-up `GT-E9999` all work, with `NetFront/3.5` or `4.2`. `SAMSUNG-SGH-E250` does not.
- **Sony Ericsson:** `SonyEricssonK800i/R1KG Profile/MIDP-2.0 Configuration/CLDC-1.1` worked at first, but got 403 on 3 of 3 IPs on 26 October 2026; with `Browser/NetFront/3.3` it always got 403.
- `Profile/MIDP-2.0 Configuration/CLDC-1.1` alone, or after an unknown device name, gets "Update your browser".

Working user agents:

```text
Nokia6230i/2.0 (03.80) Profile/MIDP-2.0 Configuration/CLDC-1.1
Nokia6230/2.0 (05.50) Profile/MIDP-2.0 Configuration/CLDC-1.1
Nokia6280/2.0 (03.60) Profile/MIDP-2.0 Configuration/CLDC-1.1
Nokia7610/2.0 (5.0509.0) SymbianOS/7.0s Series60/2.1 Profile/MIDP-2.0 Configuration/CLDC-1.0
Nokia7610/2.0 (7.0642.0) SymbianOS/7.0s Series60/2.1 Profile/MIDP-2.0 Configuration/CLDC-1.0
SAMSUNG-GT-E1200/E1200XXKL1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/3.5
SAMSUNG-GT-E1080/E1080XXJA1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/3.5
SAMSUNG-GT-C3300K/C3300KXXKC1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/3.5
SAMSUNG-GT-E2121B/E2121BXXJD1 Profile/MIDP-2.0 Configuration/CLDC-1.1 TSS/2.5 Browser/NetFront/4.2
```

The JavaScript wall never appeared for any of them: Google either serves the basic page or refuses outright.

- Each result is a `div.zMzFAb` with title `a.fuLhoc span.CVA68e`, snippet `div.taTFJ span.FrIlee`, and a link `/url?q=<real url>&…`, so no goto resolution is needed.
- A page is 22–37 KB decompressed but 4.5–7.4 KB on the wire with gzip, plus about 1.3 KB of response headers, against 162–245 KB for the replayed page. With a new connection per search, an estimated $0.02–0.04 per 1,000 successful searches at $2.20/GB; the TLS handshake share is not measured.
- There is no AI Overview, so `--ai-overview` still needs minted cookies.
- IP limits still apply: an IP Google has flagged gets `/sorry` here too.
- The `CONSENT=YES+` cookie is copied from SearXNG; whether it is needed was not tested.
- SearXNG's engine ([`searx/engines/google.py`](https://github.com/searxng/searxng/blob/master/searx/engines/google.py), [discussion](https://github.com/searxng/searxng/issues/6359)) requests `/wml/search` instead. That endpoint answered 403 to all 20 requests, with both Chrome and Android TLS profiles.
- Google has closed user-agent loopholes like this before, so it may stop working without notice.

### Generating the cookie in a JavaScript runtime: rejected

The wall runs a BotGuard virtual machine ("SearchGuard") that writes an `SG_SS` cookie, then reloads the URL with `&sei=<id>`; that request upgrades `__Secure-ENID`. Running the wall's scripts in goja with stub `window`, `document` and `navigator` objects produced an `SG_SS` of the right shape and length (1,069–1,272 characters) in 70–250 ms, but the follow-up request got `/sorry`, while real browsers on the same proxy pool got results.

Others report the same: an `SG_SS` generated in Node is rejected with a 429 that also flags the IP for a while ([searxng#5286](https://github.com/searxng/searxng/issues/5286)). The same thread reports that the token encodes a slice of a JavaScript error stack trace, so a runtime would likely need Chrome's exact `Error.stack` format as well as every browser property the VM reads.

| Source | What it covers |
|---|---|
| [Sec-CH-Lemon/google-search-guard-vm-reversing](https://github.com/Sec-CH-Lemon/google-search-guard-vm-reversing) | The browser properties the VM reads, its opcodes, and the `SG_SS` fields; analysis only, not a solver |
| [RayenMlayeh/gsearch, F-0002](https://github.com/RayenMlayeh/gsearch/blob/main/docs/findings/F-0002-serp-js-gate-sg-ss.md) | The wall, the `SG_SS` cookie format, and where Google decides to block |
| [LuanRT/BgUtils](https://github.com/LuanRT/BgUtils) | YouTube's BotGuard run in jsdom; YouTube accepts its tokens |

## Reference

`--json` and the API return:

| Field | Meaning |
|---|---|
| `query` | The query, trimmed |
| `results` | `{position, title, url, snippet}` per organic result |
| `aiOverview` | With `--ai-overview`: `found`, `markdown`, `sources` (`{title, url}`) |
| `provider` | `replay` for a pooled cookie, `patchright` for a fresh mint |

The CLI prints the overview, then numbered results, and exits non-zero when there were neither. The API answers `400` for a missing `query`, `408` on timeout, `429` when the queue is full, and `502` when the browser search was blocked or failed.
