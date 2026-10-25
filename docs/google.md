# Google search

`pagelode google <query>` returns Google's organic results: position, title, destination URL, and snippet. `--ai-overview` adds the AI Overview as Markdown with its sources. Most searches cost one HTTP request for the results page: a pooled Google cookie is replayed over tls-client, and the browser service runs only to mint a new cookie.

```sh
pagelode google best coffee london
pagelode google --ai-overview why is the sky blue
pagelode google --json --ai-overview 'how do tides work'
curl -sS http://localhost:8083/google -H 'content-type: application/json' -d '{"query":"how do tides work","aiOverview":true}'
```

## How a search runs

```mermaid
flowchart TD
    Query[query] --> Take{cookie in the pool?}
    Take -- yes --> Replay["GET google.com/search?hl=en&q=… over tls-client with the cookie"]
    Replay --> Results{results page?}
    Results -- yes --> Parse[read results, and the AI Overview when asked]
    Results -- "no: wall or /sorry" --> Retire[retire the cookie] --> Tries{3 cookies tried?}
    Tries -- no --> Take
    Tries -- yes --> Mint
    Take -- no --> Mint["browser search on a one-off identity"]
    Mint --> Pool["pool its __Secure-ENID session (1 search used)"]
    Pool --> Parse
    Parse --> Resolve["resolve google.com/goto links, 8 at a time"]
```

- **The cookie.** A browser search mints a `__Secure-ENID` cookie that Google accepts over plain HTTP; a cookie from plain HTTP gets the JavaScript wall. See [which cookie the replay needs](browser-service.md#google-which-cookie-the-replay-needs).
- **One identity per cookie.** Each mint renders in a fresh browser identity (`once-<random>`) that is deleted afterwards, so every mint yields a new cookie. With `PAGELODE_PROXY_URL` set, the identity gets its own proxy session when the URL has a session placeholder, and the cookie is replayed through the exact proxy URL the browser used; a Google `/sorry` page is solved by CapSolver when `CAPSOLVER_API_KEY` is set, as for other renders.
- **Search limit.** A cookie serves `PAGELODE_GOOGLE_COOKIE_SEARCHES` searches (default 40), counting the minting search, and leaves the pool when it reaches the limit or gets the JavaScript wall. The pool picks the least-used cookie. Google blocked cookies on their 41st search in the [measurements](browser-service.md#google-cookie-pool-measurements), whatever the pace.
- **`/sorry` blocks an IP, not a cookie.** Without a proxy every cookie shares the machine's IP, so a `/sorry` (HTTP 429) answer fails the search, keeps the cookie, and attempts no browser mint: the other cookies would hit the same block. With a proxy each cookie has its own exit IP, so a `/sorry` retires only that cookie and the search moves on to the next one.
- **Proxy mode.** A process with `PAGELODE_PROXY_URL` set uses only cookies minted through a proxy, and one without uses only cookies minted directly, since a cookie only works from its own IP. Both kinds can share the table.
- **Persistence.** With `PAGELODE_DATABASE_URL` the pool is the `pagelode.google_cookies` table: each cookie's session (cookies, browser headers, user agent, proxy URL), search count, mint and last-use times, and when it was blocked. Every process loads the usable cookies at start and writes each search through. Without a database the pool lives for one process, so a one-shot CLI search always mints.
- **Stocking the pool.** `pagelode google --fill-pool <n>` mints cookies with `--workers` browser searches at once until the pool holds `n` usable ones, then exits; a pool of `n` cookies serves about `40 × n` searches. It stops after `--stop-after-failures` failed mints in a row (default 30, 5 s apart), which is what a down browser service or an exit IP Google has started blocking looks like. From one IP, Google answered `/sorry` after about 340 mints at 70–90 per minute (see the [measurements](browser-service.md#google-cookie-pool-measurements)), so mint slower or spread minting over proxy sessions. Cookies carry a 395-day expiry, but how long Google honours an unused one, and whether the exit IP stays the same that long, is not measured.
- **Same exit IP.** A cookie works only from the network that minted it. Without a proxy, PageLode and the browser service must leave through the same IP, as they do on one machine.
- **Headless.** With `BROWSER_SERVICE_HEADLESS=true` the browser service launches Chrome with its headed user agent, because Google sends `HeadlessChrome` straight to `/sorry`; see [configuration](browser-service.md#configuration).

## Organic results

Results are the links in `#rso` whose anchor holds an `<h3>` title, in page order, outside the AI Overview. Links to Google itself (related searches, help) and repeated URLs are skipped. The snippet is the longest `[data-sncf]` text in the result, without Google's trailing `Read more`. Ads (outside `#rso`) and People also ask are not results.

## Destination URLs

Google links results and overview sources through opaque `https://www.google.com/goto?url=…` tokens. Each one answers a plain GET with a `302` to the destination, so PageLode resolves every goto link in the results, the sources, and the overview Markdown with one request each, eight at a time, through the search's proxy but without its Google cookie, so lookups do not count against the cookie. A link that fails to resolve stays as its goto URL.

## AI Overview

The overview is the `[data-scope-id="turn"]` element around the heading `AI Overview`. Google sends only its first sections as markup; the rest sits in inline `jsl.dh(…)` scripts that fill empty `sdh_…` slots once Google's JavaScript runs. PageLode fills those slots from the same HTML, then:

- removes the headings (`AI Overview`, `AI Mode replied:`), buttons, images, and everything from the `AI responses may include mistakes` notice on;
- removes inline citation chips and source cards, and lists their links as `sources`, one per URL with the longest label, skipping Google's own help links;
- converts the rest to Markdown with the extractor PageLode uses for pages.

## Output

`--json` and the API return:

| Field | Meaning |
|---|---|
| `query` | The query searched, trimmed |
| `results` | `{position, title, url, snippet}` for each organic result |
| `aiOverview` | Present when requested: `found`, `markdown`, and `sources` (`{title, url}`); `found` is false when Google showed no overview |
| `provider` | `replay` for a pooled cookie, `patchright` when the search minted a cookie |

The CLI prints the overview (when asked) and then the numbered results, and exits non-zero when Google returned neither results nor an overview.

| API status | When |
|---|---|
| 400 | Body is not one JSON object with a non-empty `query` (and optional `aiOverview`) |
| 408 | The request timed out (`PAGELODE_REQUEST_TIMEOUT`) |
| 429 | The extraction queue is full |
| 502 | The browser search was blocked or the browser service failed |

Searches use `hl=en`; other languages change the labels PageLode matches.

## Capacity

Estimates from the [measurements](browser-service.md#google-cookie-pool-measurements); `pagelode google` has not been load-tested.

| Factor | Figure | Consequence |
|---|---|---|
| Replayed search | about 0.8–1.6 s with `/goto` resolution (direct IP; mobile proxies are likely slower) | one concurrent slot serves about 1 search per second |
| Concurrency | `PAGELODE_MAX_CONCURRENCY` (default 20) per process | about 13–20 searches per second per process; run more processes on the same database for more |
| Cookie budget | 40 searches per cookie | 10 searches per second spends about 900 cookies an hour |
| Minting | about 31 cookies a minute through Evomi mobile with 12 workers (43% of attempts); about 300 from one direct IP before `/sorry` | sustains roughly 20 searches per second over time; a stocked pool bursts above that until it runs out |
| Storage | about 1.6 KB per stored session | 100,000 cookies is about 165 MB, which every process loads at start |
| Bandwidth | about 1 MB per results page | 10 searches per second is about 36 GB an hour through the proxy |
| Cookie lifetime | 395-day cookie expiry; the proxy IP a cookie is bound to may change sooner | the usable pool is what can be spent before its IPs rotate; not yet measured |

With a proxy, each cookie has its own exit IP, so throughput grows with the number of cookies until minting, proxy bandwidth, or cookie lifetime runs out. Without one, every search shares one IP, and that IP's rate limit is the ceiling. A single cookie was used at one search every 3 s and every 15 s without trouble; faster use of one cookie is untested.
