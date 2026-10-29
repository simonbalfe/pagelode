---
type: Reference
title: Browser service
description: How the Node and Hono browser service renders pages, manages identities, sessions, and profiles, and exposes its HTTP and CDP API.
tags: [browser, patchright, api, identities]
sources:
  - resource: ../browser-service/src/
    title: Browser service source
  - resource: ../pkg/browser/
    title: Go browser client
  - resource: ../pkg/fetch/signatures.json
    title: Shared block and challenge signatures
generated: { by: human:simon, at: 2026-10-25T22:35:43Z }
---
# Browser service

The browser service runs every browser for PageLode; Go has no browser of its own. It is a separate Node + Hono application in [`browser-service/`](../browser-service) with its own image, so browser capacity scales independently of the Go core and agents can drive browsers directly over CDP. Node runs the TypeScript sources directly through type stripping, so there is no build step.

## Where it fits

```mermaid
flowchart LR
    Caller[API client / CLI] --> Core[PageLode core, Go]
    Agent[Agent or script] -->|CDP over WebSocket| Service
    Core -->|tls-client: HTTP, replay, CapSolver| Web[Target sites]
    Core -->|"POST /v1/render"| Service[Browser service, Node + Hono]
    Service --> Chrome[Google Chrome via Patchright]
    Chrome --> Web
```

| Concern | Owner |
|---|---|
| HTTP tier (tls-client Chrome fingerprint), classification, extraction, route memory and clearances (persisted in Postgres), escalation order, identity keys, proxy sessions, when to rotate an identity, every CapSolver task (Cloudflare, Google `/sorry`, DataDome slider) | Go core |
| Chrome processes, identities bound to a proxy, challenge settling, DataDome device-check wait, challenge facts, profiles, CDP sessions, concurrency limit, cleanup | Browser service |
| Block patterns and challenge signals | Shared: [`pkg/fetch/signatures.json`](../pkg/fetch/signatures.json), read by both |

The service holds no CapSolver key. A render that ends on a captcha returns that page with a `challenge` fact; Go solves it (see [Captchas](#captchas)) and renders again with the solved cookie.

The service returns browser facts (HTML, status, headers, cookies, a remaining challenge, traffic). It never decides whether a page is usable; Go classifies every result.

## Running it

| How | Command | Browser |
|---|---|---|
| Local development | `make run-browser` (or `node src/server.ts` in `browser-service/`) | Your installed Google Chrome with a visible window |
| Docker | `docker build -f browser-service/Dockerfile -t pagelode-browser-service .` from the repository root, so the image can copy `signatures/` | Google Chrome, headed, on a virtual display |
| Both services | `BROWSER_SERVICE_TOKEN=… docker compose up` | `pagelode` calls `browser` at `http://browser:8090` |

Open `http://127.0.0.1:8090/` for the dashboard: open and close sessions, copy CDP URLs, and run test renders with a preview.

## Source layout

Each feature folder owns its routes, request schema, and logic. `app.ts` only composes them.

| Path | Owns |
|---|---|
| `src/server.ts` | Entry point: config, wiring, `@hono/node-server` with a `ws` WebSocket server for the CDP relay, graceful shutdown |
| `src/app.ts` | Hono app: error format, health, auth, body limit, feature routers under `/v1`, dashboard |
| `src/config.ts` | `BROWSER_SERVICE_*` environment |
| `src/render/` | `POST /v1/render`: `schema.ts`, `renderer.ts` (identity or profile, limiter, deadline), `page.ts` (one page render, settle, `wait_for`, headers), `challenge.ts` (signal-based detection and settling from `signatures.json`), `datadome.ts` (waits for DataDome's device check), `capture.ts` (network capture), `replay.ts` (headers and cookies for HTTP replay) |
| `src/sessions/` | `/v1/sessions` and the CDP relay: `schema.ts`, `sessions.ts` (lifecycle), `devtools.ts` (debug port, endpoint discovery, WebSocket relay) |
| `src/identities/` | `/v1/identities`: `pool.ts` (warm identities bound to a proxy), `routes.ts` |
| `src/profiles/` | `store.ts` (profile directories and saved cookies), `locks.ts` (one owner per profile) |
| `src/browser/` | `launch.ts` (the single Chrome launch path), `persona.ts` (geo lookup, languages, timezone, WebRTC preferences) |
| `src/shared/` | `errors.ts`, `schemas.ts` (shared field validators), `http.ts` (token check), `limiter.ts`, `log.ts` |
| `public/` | Dashboard (static HTML, CSS, and JavaScript) |
| `desktop/`, `docker-entrypoint.sh` | Virtual desktop for the container: fluxbox and PulseAudio configuration |

## API

Every route except `GET /healthz` and the dashboard requires the token as `Authorization: Bearer <token>` or `?token=<token>`. A token is mandatory when the service listens on a non-loopback address.

| Route | Purpose |
|---|---|
| `GET /healthz` | `{ok, active, waiting, sessions}` |
| `POST /v1/render` | Render one URL and return the page |
| `POST /v1/sessions` | Open a browser for an agent; returns a CDP URL |
| `GET /v1/sessions`, `GET /v1/sessions/:id` | List or read sessions |
| `DELETE /v1/sessions/:id` | Close a session; profile sessions save cookies first |
| `WS /v1/sessions/:id/cdp` | Browser-level CDP, relayed to that session's Chrome |
| `WS /v1/sessions/:id/devtools/page/:target` | Page-level CDP |
| `GET /v1/identities` | Warm identities with IP, country, timezone, languages, usage |
| `GET /v1/identities/:key/clearance?url=` | The identity's exact proxy URL, browser request headers, and cookies for that URL, for replay over HTTP |
| `DELETE /v1/identities/:key` | Close the identity's browser and wipe its profile directory. `409` while renders are in progress; an unknown key is a no-op |

Errors always look like `{"error":{"code","message"}}`.

| Status | Code | When |
|---|---|---|
| 400 | `invalid_request` | Body or parameter fails validation, including a `proxy_url` that contains `{session}` |
| 401 | `unauthorized` | Missing or wrong token |
| 404 | `not_found`, `profile_not_found` | Unknown route, session, or profile |
| 409 | `profile_in_use`, `identity_conflict` | Profile held by a session; identity bound to another proxy or has renders in progress |
| 429 | `saturated` | Render queue full or session limit reached |
| 502 / 504 | `render_failed` | Browser error, or the render passed its hard deadline |
| 503 | `shutting_down` | Service is stopping |

### Render

| Field | Default | Notes |
|---|---|---|
| `engine` | `chrome` | `chrome` renders in a warm Patchright Chrome. `lightpanda` renders in a fresh [Lightpanda](#lightpanda) process; it takes no `capture`, `explore`, `scroll`, `toggles`, `profile`, or `identity` |
| `url` | required | `http` or `https` |
| `timeout_ms` | `45000` | 1,000 to 120,000 |
| `wait_until` | `domcontentloaded` | `commit`, `domcontentloaded`, `load`, `networkidle` |
| `cookies` | `[]` | Up to 500, carried over from the Go HTTP attempt |
| `proxy_url` | none | `http`, `https`, `socks4`, `socks5`. Must be concrete: `{session}`, `%7Bsession%7D`, or `%7bsession%7d` is rejected with `400` |
| `settle_challenge` | `true` | When the page shows a [challenge hint](#challenge-detection), detect a challenge page, click its checkbox, and wait for it to clear |
| `solve_captcha` | `true` | When the page shows a challenge hint, wait up to 15 s for DataDome's device check to pass. The service solves no captchas itself |
| `settle_ms` | `2000` | 0 to 10,000. Longest wait for the page to go quiet after load (see [Waiting for the page](#waiting-for-the-page)); `0` skips it |
| `wait_for` | none | `{selector, timeout_ms}`; `timeout_ms` 100 to 30,000, default 10,000. After settling, waits for an attached element; a timeout does not fail the render |
| `capture` | none | `{wait_ms, max_requests, max_body_bytes, max_total_bytes}` adds captured network traffic. `wait_ms` replaces `settle_ms` as the longest quiet wait. Limits: requests 1–200 (default 200), bytes per body 1–262,144 (default 262,144), total body bytes 1–2,097,152 (default 2,097,152) |
| `explore` | none | `{max_clicks}` (0 to 50, default 10) scrolls the page and clicks safe controls after the load; see [Exploring a page](#exploring-a-page) |
| `scroll` | none | `{max_steps, step_wait_ms}` scrolls the page after the load and settle so lazily loaded sections appear in `html`. `max_steps` 1 to 50 (default 12); `step_wait_ms` 100 to 5,000 (default 500). It first waits up to 4 s for the page height to settle and clears scroll locks (`overflow`, `height`, and `position` on `html` and `body`, which consent dialogs set to freeze the page), then scrolls in steps of 0.9 viewport heights. It stops after two steps with no growth and no movement, 2 s before `timeout_ms`, or when a challenge remains. Unlike `explore`, it never clicks |
| `toggles` | `false` | Click the page's monthly/annual style switch and return the HTML of each state in `variants`; see [Toggle capture](#toggle-capture) |
| `block_resources` | `false` | Abort image, font, and media requests; see [Asset blocking](#asset-blocking) |
| `block_assets` | `false` | Abort image, font, and media requests and every request to a video host; see [Asset blocking](#asset-blocking) |
| `profile` | none | Render inside a saved login profile |
| `identity` | derived | Which warm browser identity to use (see below) |

The response contains `status_code`, `final_url`, `title`, `html` (the DOM after JavaScript), `user_agent`, `headers`, `cookies`, `replay`, and, when present, `challenge`, `wait_for_matched`, `traffic`, `explored_urls`, and `variants`.

- `cookies` are the browser's cookies that apply to the requested URL or the final URL. An identity's browser is shared by every site it renders, so cookies from other sites are left out.
- `headers` are the response headers of the last main-frame document.
- `challenge` is set when a challenge remains after settling: `{vendor, url?, sitekey?, data_s?}` with `vendor` `cloudflare`, `datadome` (with the captcha frame `url`), or `recaptcha` (with `sitekey` and `data_s`). Only pages with a challenge hint are checked, so pages without one never carry `challenge`.
- `wait_for_matched` is returned only when `wait_for` was sent.
- `explored_urls` is returned only when `explore` was sent; see [Exploring a page](#exploring-a-page).
- `replay` holds the identity key, the exact proxy URL, and Chrome's own request headers (`user-agent`, `accept`, `accept-language`, `sec-ch-ua`, `sec-ch-ua-mobile`, `sec-ch-ua-platform`).
- Every render has a hard deadline of `timeout_ms` + 15 s. When it expires only that render's page is closed and the render fails with `504`; other renders on the identity carry on. If the page does not close within 10 s the browser counts as wedged: it takes no new renders, closes once its other renders finish, and the next render relaunches it.
- Chrome renders beyond `BROWSER_SERVICE_CONCURRENCY` queue, and Lightpanda renders beyond `BROWSER_SERVICE_LIGHTPANDA_CONCURRENCY` queue separately, so a cheap Lightpanda render never waits behind Chrome. Beyond `BROWSER_SERVICE_MAX_WAITING` in either queue they get `429`; Go maps `429 saturated` to `fetch.ErrSaturated`.

### Lightpanda

[Lightpanda](https://github.com/lightpanda-io/browser) (pinned to 1.0.2) is a headless browser with JavaScript (V8) and a DOM but no layout or rendering, so it uses a fraction of Chrome's memory. Go uses it to render JavaScript shells before falling back to Chrome; see [browser routing](browser-routing.md#extraction-waterfall).

Each render runs `lightpanda fetch --json --dump html` as its own process and exits, so nothing stays in memory between renders and no state is shared between sites.

- **Waiting.** With `settle_ms` above 0 it waits for network idle; otherwise it waits for `wait_until`. `timeout_ms` caps all waiting, including the document itself; a page that has not arrived by then fails with `502`. The process is killed 7 s after `timeout_ms`.
- **Request.** `proxy_url` becomes `--http-proxy`, `cookies` are loaded from a temporary file, and `wait_for` becomes `--wait-selector`.
- **Response.** `title` and `user_agent` are empty, `replay.headers` is empty (so Go never stores a Lightpanda render as a clearance), and `cookies` are those the page set during the render. Navigation failures (DNS, TLS, refused connections) and Lightpanda's own bot-challenge detection return `502 render_failed` with Lightpanda's reason, such as `lightpanda: BotChallenge`.
- **Identity.** Its user agent is `Lightpanda/<version>` and cannot claim to be Chrome, so bot-protected sites block it. Go therefore never sends it pages that HTTP already found blocked.
- **Binary.** `BROWSER_SERVICE_LIGHTPANDA_PATH`, `lightpanda` on `PATH` by default. The Docker image installs it at `/usr/local/bin/lightpanda` with a pinned checksum; `make setup` downloads it to `bin/lightpanda` and `make run-browser` points the service at it. Telemetry is disabled.

Go always sends `settle_ms` (from `PAGELODE_BROWSER_SETTLE_MS`) and its capture limits (`fetch.MaxCapture*`: 200 requests, 256 KiB, 2 MiB). Anonymous Go Chrome renders also send an `identity` key and a concrete `proxy_url`; Lightpanda renders send the identity's `proxy_url` only.

### Asset blocking

Both switches route every request of the page through Patchright and abort the ones they match; documents, scripts, stylesheets, XHR, and fetch requests always load (`src/render/page.ts`).

- `block_resources` aborts `image`, `font`, and `media` requests. Go sends it on every plain Chrome render (not on captured or explored ones), so it is the default for `extract`, `check`, and `map --render`.
- `block_assets` aborts the same types plus every request to a video host: `youtube.com`, `youtube-nocookie.com`, `youtu.be`, `ytimg.com`, `googlevideo.com`, `vimeo.com`, `vimeocdn.com`, `wistia.com`, `wistia.net`, `vidyard.com`, `brightcove.com`/`.net`, `jwplayer.com`, `jwpcdn.com`, `jwplatform.com`, `dailymotion.com`, `dmcdn.net`, `loom.com`, `twitch.tv`, `streamable.com`, `mux.com`, `videodelivery.net`, `cloudflarestream.com`, `sproutvideo.com`, and `vzaar.com`, and their subdomains. A main-frame navigation is never aborted, and video hosts are left alone when the requested URL is itself on one. It applies to captured, explored, scrolled, and toggled renders too, so captured `traffic` then lists the aborted requests as failed.

Go sends `block_assets` on every Chrome render when `PAGELODE_BROWSER_BLOCK_ASSETS=true` (`browser.Client.WithBlockAssets`), or for one request with `--block-assets` / `blockAssets` on `extract`, `check`, and `map` (`fetch.WithBlockAssets` on the render context). It is off by default. Lightpanda renders never carry it.

Measured on 28 October 2026 with headless Chromium, `domcontentloaded` plus 4 s:

| Page | No blocking | `block_resources` | `block_assets` |
|---|---|---|---|
| `https://www.sharpist.com` | 76 requests, 1,460 KB | 30 requests, 826 KB | 30 requests, 827 KB |
| `https://www.gong.io/` | 152 requests, 4,623 KB | 120 requests, 3,625 KB | 120 requests, 3,473 KB |
| `https://www.chilipiper.com/` | 162 requests, 2,708 KB | 110 requests, 2,269 KB | 111 requests, 2,268 KB |

The rendered HTML was the same size in each mode. Over the default `block_resources`, `block_assets` saves only what video embeds load, so it matters most on captured and explored renders, which otherwise block nothing: a `capture` render of `https://www.gong.io/` completed 119 requests without it and 96 with it, with 50 aborted.

### Waiting for the page

After navigation (and after any challenge settling and `wait_for`), the service waits until the page goes quiet, up to `settle_ms` (or `capture.wait_ms`) (`src/render/activity.ts`):

- **Quiet** means 200 ms with no `document`, `script`, `xhr`, or `fetch` request in flight and no DOM change (child list or text; attributes are ignored, so animations do not keep a page busy).
- **Measured from the start of the wait**, so a page always gets at least 200 ms of observation after load.
- **Images, fonts, stylesheets, and media are ignored**; they do not change the extracted text.
- **DOM changes** are counted by a `MutationObserver` that Patchright runs in an isolated world, polled every 50 ms; the page cannot see it.
- **Never quiet** (polling, streaming) means the full `settle_ms` cap.

### Challenge detection

Challenge work runs only when the page shows a **hint**, checked once after navigation from cheap facts (`challenge_hint` in the debug log):

| Hint | Source |
|---|---|
| Main document status `401`, `403`, `429`, or `503` | `challenge.hint_statuses` |
| An `x-datadome` response header | `challenge.hint_headers` |
| The `cf-mitigated: challenge` header | `challenge.headers` |
| A `__cf_chl_` URL marker | `challenge.url_contains` |
| A challenge title such as "Just a moment" | `challenge.titles` |

Without a hint the service skips Cloudflare settling, the DataDome device-check wait, and the final challenge report, so it never copies the page text out of the browser. With a hint it runs the full checks: the signals above plus a body text list and selectors (`#challenge-form`, the challenge-platform form, the orchestrate script). `.cf-turnstile` and the Turnstile iframe are click targets only, not detection signals. DataDome and reCAPTCHA use `captchas.datadome_frame` and `captchas.recaptcha_widget`.

### Exploring a page

`explore: {max_clicks}` (0 to 50, default 10) makes the render scroll and click so lazily loaded and hidden links appear in `html` (`src/render/explore.ts`). It runs after the normal load and settle, and is skipped when a challenge remains.

1. **Scroll.** The page scrolls in steps of 0.9 viewport heights, 250 ms apart, until `scrollHeight` stops growing at the bottom (at most 20 steps).
2. **Click.** Up to `max_clicks` safe controls are clicked one at a time with real mouse events (move, pause, click), the same way challenge settling clicks. After each click the page gets up to 1 s to go quiet.
3. **Return.** When a click changes the page URL (a navigation or `history.pushState`), the new URL is recorded and the service goes back, or reloads the start URL, so later clicks run on the start page. Controls that open a popup have the popup closed.

Clicked: `[aria-expanded="false"]`, `summary`, `[role=tab]`, common navigation menu toggles, `a[rel=next]`, and `button`/`a` elements whose label (text or `aria-label`, at most 60 characters) matches `load more|show more|view more|see more|next|more results|older|expand`. Toggles and buttons go first; links that navigate go last, so content revealed by earlier clicks is not lost to a reload. A control that stays visible after a click, such as "Load more", is clicked again only if the DOM grew since the last click.

Never clicked:

- anything inside a `<form>` or `[role=form]`, any `input`, `select`, or `textarea`, and anything that contains one
- any control whose text, `aria-label`, `title`, `value`, or `href` matches `log ?out|sign ?out|delete|remove|buy|checkout|purchase|pay|subscribe|unsubscribe|cancel|order|submit|confirm|donate`
- links to another origin, `target` other than `_self`, `download` links, and `mailto:`, `tel:`, or other non-HTTP links (`javascript:` links are allowed)
- hidden, disabled, `aria-disabled`, `inert`, or covered controls, and tabs already selected

The response gains `explored_urls`: distinct same-origin absolute URLs the page became after a click, excluding the start URL, at most 200. It is always present when `explore` was sent (empty if nothing changed the URL). `html`, `title`, and `final_url` describe the start page after exploration, so `status_code`, `headers`, and `replay` still come from the original document. The work counts against `timeout_ms`; exploration stops 2 s before it. Go's `Client.Explore` sends `explore` and maps `explored_urls` to `Document.ExploredURLs`.

### Toggle capture

`toggles: true` makes the render click a billing-period switch, such as the monthly/annual toggle on a pricing page, and return the page in each state (`src/render/toggles.ts`). It runs after the normal load, settle, and any `scroll` or `explore`, and is skipped when a challenge remains. `html`, `title`, and `final_url` still describe the page as loaded.

1. **Find.** The service looks for visible, enabled controls (buttons, links that stay on the page, labels, radios, checkboxes, tabs, switches, and `aria-pressed`/`aria-checked`/`aria-selected` elements, then pointer-cursor text elements) whose label, at most 60 characters, reads as monthly (`monthly`, `per month`, `billed monthly`) or annual (`annual`, `yearly`, `per year`, `billed annually`). A group with one control per period wins; otherwise a lone switch or checkbox whose surrounding text names both periods.
2. **Click.** Each period not already active is clicked with a real click (a DOM `click()` when the real one fails), then the page gets up to 1.5 s to go quiet. Main-frame navigations are aborted and popups are closed; if the URL path still changes, the service goes back and stops.
3. **Return.** `variants` holds `{label, html}` for the starting state and each new state, at most 3, with identical DOMs dropped. `label` is `monthly` or `annual`, or `default` when the starting state could not be told apart. It is an empty list when no switch was found. Clicking stops 3 s before `timeout_ms`.

Never clicked: controls whose label matches `buy|checkout|purchase|subscribe|sign up|sign in|log in|get started|start|trial|contact|demo|book|order|cart|download|pay now|choose|upgrade|register|try` or contains a price. The service only clicks and returns HTML; Go converts each variant to Markdown. Go sends `toggles` when `fetch.WithToggles` is set on the render context (`pagelode extract --toggles`) and maps `variants` to `Document.Variants`.

### Sessions for agents

`POST /v1/sessions` accepts `proxy_url`, `profile`, `create_profile`, `headless`, `ttl_seconds` (30 to 86,400, default 900), and `start_url`. Each session is its own Chrome process with its own profile directory and a debugging port bound to `127.0.0.1` inside the service; agents reach it only through the authenticated relay.

```js
import { chromium } from "patchright";

const session = await fetch("http://127.0.0.1:8090/v1/sessions", {
  method: "POST",
  headers: { authorization: `Bearer ${token}`, "content-type": "application/json" },
  body: JSON.stringify({ start_url: "https://example.com" }),
}).then((response) => response.json());

const browser = await chromium.connectOverCDP(`${session.cdp_url}?token=${token}`);
```

- Sessions expire after `ttl_seconds`. Closing deletes anonymous profile directories.
- Attach with Patchright or Playwright running on **Node**. Bun's Playwright client cannot `connectOverCDP`, even directly to Chrome.
- A raw CDP client gets Chrome as-is; Patchright's evasions apply only when the client is Patchright.

### Profiles

`pagelode profile login <name> <URL>` opens a headed profile session (one-hour lifetime), prints its CDP URL, and waits for Enter. Closing the session saves the cookies to `BROWSER_SERVICE_PROFILES_DIR/<name>`. Later renders and captures with `profile` reuse that login. Only one owner may hold a profile: renders on the same profile run one at a time, and a profile held by a session returns `409`.

## Identities and rotation

An identity is one warm Chrome with its own profile directory (cookies, storage, cache), bound to one exact proxy URL, and a persona that matches the proxy's location. Go owns the keys and proxy sessions; the service only binds them.

```mermaid
flowchart TD
    Go["Go: identity key pl-hash-gN + concrete proxy URL"] --> Request["render with identity + proxy_url"]
    Request --> Pool{warm identity?}
    Pool -- "yes, other proxy" --> Conflict[409 identity_conflict]
    Pool -- no --> Geo["look up exit IP through the proxy (ipinfo.io)"]
    Geo --> Persona["timezone, languages, Accept-Language, WebRTC policy"]
    Persona --> Launch["launch Chrome with TZ, LANG, --lang, Preferences"]
    Pool -- yes --> Render
    Launch --> Render[render page]
    Render --> Blocked{"Go: same host blocked twice in a row?"}
    Blocked -- "yes, changeable session" --> Next["Go: generation + 1, persist, new session and IP"]
    Next --> Rotate["best-effort DELETE /v1/identities/:old-key"]
```

- **Key in the service.** `identity` from the request; otherwise `default` without a proxy, or `proxy-<hash of the proxy URL>`. `acquire(key, proxy)` binds a key to its proxy; a different proxy for the same key returns `409`. The profile directory is `identity-<hash of key>`. There are no generations in the service.
- **Key in Go** (`pkg/browser/identity.go`). `PAGELODE_BROWSER_IDENTITIES` slots; a host belongs to slot `fnv(lowercased hostname) % slots`. Slot 0's key is `pl-<hash of PAGELODE_PROXY_URL template>-g<generation>` and slot `n` ≥ 1's is `pl-<hash>-s<n>-g<generation>`, so one slot keeps the single-identity keys and stored state. The proxy session id is derived from the key, so it is stable across runs. Each slot's generation is stored in Postgres (`PAGELODE_DATABASE_URL`); without a database it restarts at 0 in every process. With several `PAGELODE_BROWSER_URL` nodes, slot `n` renders on node `n % nodes`, and profile renders and sessions on node `fnv(profile) % nodes`.
- **Proxy session.** Go fills `{session}` (raw or URL-encoded) or a provider password token (`_session-`, `_hardsession-`, `_lockedsession-`) in the template (`browser.ProxyWithSession`). Profiles use a session derived from `profile:<name>`; ad-hoc sessions get a random one. Plain HTTP for a host uses the proxy of the identity that owns the host, so HTTP and the browser share one exit IP per host.
- **Rotation.** When one host blocks its identity on 2 consecutive renders (status 401, 403, or 429, or a `challenge` fact) and the proxy has a changeable session, Go moves that host's slot to its next generation, persists it, and best-effort deletes the old identity on the node that served the render. Other slots keep their identities. A delete that fails (for example `409` while renders are in progress) is retried on later rotations. Without a changeable session there is no rotation.
- **Persona.** With an HTTP(S) proxy the service looks up the exit IP through that proxy. The country selects languages (for example GB gives `en-GB, en-US, en`) and the timezone comes from the lookup. They are applied natively: `TZ` and `LANG` in Chrome's environment, `--lang`, and `intl.accept_languages` in the profile. Nothing is emulated with JavaScript, because Cloudflare detects emulated values.
- **WebRTC.** With a proxy, the profile sets `webrtc.ip_handling_policy` to `disable_non_proxied_udp`, so WebRTC cannot reveal the server's real IP.
- **Pool.** Up to `BROWSER_SERVICE_MAX_IDENTITIES` browsers stay warm; the least recently used idle one is closed when a new identity is needed. Its profile stays on disk, so cookies such as `cf_clearance` survive.
- **Memory.** An identity's Chrome closes after `BROWSER_SERVICE_IDENTITY_IDLE_MS` without renders, and is restarted once it has served `BROWSER_SERVICE_IDENTITY_MAX_RENDERS` renders and has none in progress, which drops the renderer processes and service workers it has built up. The next render relaunches it on the same profile. Every Chrome blocks service workers, caps its disk cache at `BROWSER_SERVICE_DISK_CACHE_MB`, and shares `BROWSER_SERVICE_SHARED_RENDERERS` renderer processes across all its tabs (`--renderer-process-limit` with site isolation off). See [memory measurements](#memory-measurements).
- **Launches.** One launch at a time per identity; concurrent renders wait for it. A profile directory never has two Chromes: a relaunch waits until the previous browser has exited, and a browser is only closed when no render is using it. A launch is bounded at 30 s and a close at 15 s, after which the browser's process group is killed (pid from the profile's `SingletonLock`). A failed launch fails every render waiting on it at once with `502 render_failed` (`browser launch for identity "<key>" failed: …`); the next render starts a fresh launch.
- **Process lifecycle.** `SIGTERM`, `SIGINT`, `SIGHUP`, an uncaught exception, or an unhandled rejection stops the listener and closes every identity and session Chrome at once, without waiting for open HTTP connections; the process exits after at most 25 s. On start the service SIGKILLs orphaned Chrome (parent pid 1) left by a previous instance that was killed outright, matched by a `--user-data-dir` under `BROWSER_SERVICE_DATA_DIR` or `BROWSER_SERVICE_PROFILES_DIR`, plus orphaned crashpad handlers for those directories when no live Chrome uses them. Chrome still owned by another running service is left alone. It also deletes leftover temporary session profiles in `<BROWSER_SERVICE_DATA_DIR>/sessions`. Run with `--watch` (`make run-browser`) or restart after code changes; a long-running process keeps the code it started with.

## Clearance replay

A browser render earns a site's clearance once: cookies such as Cloudflare's `cf_clearance`, DataDome's `datadome`, or Google's session cookies. PageLode then reuses that clearance over its cheap tls-client loader for later requests to the same host.

```mermaid
flowchart LR
    Request[extract URL] --> Known{clearance for host?}
    Known -- yes --> Replay["replay: tls-client, same proxy IP, browser headers, cookies"]
    Replay -- usable --> Done[result, provider replay]
    Replay -- blocked --> Forget[forget clearance]
    Known -- no --> Waterfall[normal waterfall]
    Forget --> Waterfall
    Waterfall -- browser success --> Record[remember clearance for PAGELODE_ROUTE_TTL, in Postgres]
    Record --> Done
```

| Replayed | Source |
|---|---|
| Exit IP | The identity's exact proxy URL from `replay.proxy_url` |
| Cookies | Every cookie in the identity's browser after the render |
| User agent and client hints | Chrome's real request headers from the main document request |
| Header order | Chrome's navigation order, including `sec-fetch-*` and `priority` |
| TLS handshake | tls-client's newest Chrome profile (`Chrome_152`) |

- PageLode keeps clearances per host (`pkg/fetch/clearances.go`) for `PAGELODE_ROUTE_TTL` and tries replay before the waterfall. With `PAGELODE_DATABASE_URL` set they are written through to Postgres, so they survive restarts and separate CLI runs. They contain cookies, browser headers, and the proxy URL, so restrict access to the database.
- A blocked replay forgets the clearance and runs the normal waterfall, which harvests a fresh one.
- Replayed results report provider `replay`.
- Other tools can read the same data from `GET /v1/identities/:key/clearance`.

## Fingerprint

The Docker image runs real Google Chrome with a normal window on a virtual Linux desktop, because headless Chrome fails bot checks. Each surface below was measured inside the container with a probe page, on the Debian bookworm image; the image moved to trixie for Lightpanda on 26 October 2026 and these values have not been re-measured since.

| Surface | How the image provides it | Measured |
|---|---|---|
| Browser | Google Chrome stable, headed, driven by Patchright | `navigator.webdriver` false, real Chrome TLS (JA4 `t13d1517h2…`) and HTTP/2 fingerprint |
| Display | Xvfb at 1920×1080 | `screen` 1920×1080, colour depth 24 |
| Desktop | fluxbox with a 34 px top panel, windows maximized | usable area 1920×1046 at top 34, window at 0,34, like a GNOME desktop |
| Graphics | Mesa software rendering through ANGLE (`--use-angle=gl`) | WebGL and WebGL2 present: `ANGLE (Mesa, llvmpipe …, OpenGL 4.5)` |
| Audio | PulseAudio with virtual speakers and microphone | `enumerateDevices`: `audioinput, audiooutput` |
| Fonts | Liberation, DejaVu, Noto (incl. CJK and colour emoji), Cantarell | Linux desktop font set |
| Locale and time | Per identity from the proxy location; container `TZ` otherwise | `Intl` timezone and locale match the exit IP |

Some values are the same for every identity in one container: canvas and audio hashes, the WebGL renderer, fonts, screen, and CPU count. That matches many real users on identical hardware. The service deliberately does not add canvas noise or override values in JavaScript, since inconsistent or randomised fingerprints are themselves detectable.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `BROWSER_SERVICE_HOST` | `127.0.0.1` | Listen address (`0.0.0.0` in Docker) |
| `BROWSER_SERVICE_PORT` | `8090` | Listen port |
| `BROWSER_SERVICE_TOKEN` | empty | Required unless the host is loopback |
| `BROWSER_SERVICE_CONCURRENCY` | `16` | Renders at once. 16 used about half of a 12-core M4 Pro |
| `BROWSER_SERVICE_MAX_WAITING` | `100` | Queued renders before `429` |
| `BROWSER_SERVICE_MAX_SESSIONS` | `4` | Open CDP sessions |
| `BROWSER_SERVICE_MAX_IDENTITIES` | `8` | Warm render identities |
| `BROWSER_SERVICE_IDENTITY_IDLE_MS` | `120000` | Close an identity's Chrome after this long without renders; `0` keeps it open |
| `BROWSER_SERVICE_IDENTITY_MAX_RENDERS` | `200` | Restart an identity's Chrome after this many renders, once it is idle; `0` never restarts it |
| `BROWSER_SERVICE_SHARED_RENDERERS` | `4` | Renderer processes per Chrome, shared by all its tabs, with site isolation off; `0` keeps Chrome's one process per site |
| `BROWSER_SERVICE_DISK_CACHE_MB` | `32` | Chrome HTTP cache size per profile; `0` uses Chrome's default |
| `BROWSER_SERVICE_LIGHTPANDA_PATH` | `lightpanda` | Lightpanda binary for `engine: "lightpanda"` |
| `BROWSER_SERVICE_LIGHTPANDA_CONCURRENCY` | `16` | Lightpanda renders at once, in their own queue apart from Chrome |
| `BROWSER_SERVICE_HEADLESS` | `false` | Headless Chrome is launched with its headed user agent: the service reads Chrome's user agent once from a throwaway headless launch and passes it with `HeadlessChrome/` replaced by `Chrome/` as `--user-agent`, which Google search accepts. Other headless signals remain; keep it off for Cloudflare-protected sites |
| `BROWSER_SERVICE_CHANNEL` | `chrome` on macOS and Windows, bundled Chromium on Linux | `chrome` in the Docker image |
| `BROWSER_SERVICE_EXECUTABLE_PATH` | empty | Explicit browser binary |
| `BROWSER_SERVICE_CHROME_ARGS` | empty | Extra Chrome flags; the image sets the Mesa graphics flags |
| `BROWSER_SERVICE_PROFILES_DIR` | user config dir + `pagelode/profiles` | Saved login profiles |
| `BROWSER_SERVICE_DATA_DIR` | platform data dir | Identity profile directories |
| `BROWSER_SERVICE_DEBUG` | `false` | JSON logs for launches, navigation, challenges, identities |
| `TZ` | `Etc/UTC` (compose: `BROWSER_TZ`) | Timezone for identities without a proxy |

PageLode reaches the service through `PAGELODE_BROWSER_URL` and `PAGELODE_BROWSER_TOKEN`.

## Captchas

`browser.Solver` in Go wraps the browser client for extraction, discovery, and email finding. It runs only when `CAPSOLVER_API_KEY` is set in the PageLode process, and acts only on the service's `challenge` facts.

| `challenge` fact | Go action | Then |
|---|---|---|
| `recaptcha` on Google `/sorry` (`www.google.*`, path `/sorry`) | Takes `sitekey` and `data_s` from the fact, solves `ReCaptchaV2Task` through the identity's proxy (`ReCaptchaV2TaskProxyLess` without one), parses the HTML form, and submits it with tls-client through the same proxy, without following the redirect | Renders again with the new `GOOGLE_ABUSE_EXEMPTION` cookie |
| `datadome` (captcha frame left after the device check) | Solves `DatadomeSliderTask` with the fact's `url`, the browser's user agent, and the identity's proxy | Renders again with the `datadome` cookie |

- A rejected Google answer (no `GOOGLE_ABUSE_EXEMPTION` cookie) or a failed CapSolver task fails the render.
- A banned DataDome IP (`t=bv`), a DataDome page without an identity proxy, or a `/sorry` fact without a sitekey returns the first render unchanged.
- Solving runs within PageLode's request deadline, outside the service's render deadline. The service's browser slot is free while CapSolver works.

## Measured results

Measured on 18 October 2026 on an Apple M4 Pro (12 cores, 24 GB), from a UK home IP without a proxy.

### Throughput

Anonymous renders sharing one warm identity, local fixture page of about 100 KB with a JavaScript fetch:

| Renders at once | Pages/s | p50 ms | p95 ms | Peak memory MB |
|---|---|---|---|---|
| 1 | 1.71 | 584 | 596 | 571 |
| 4 | 6.45 | 619 | 638 | 920 |
| 8 | 11.44 | 700 | 717 | 1,373 |
| 16 | 20.15 | 767 | 925 | 2,347 |
| 32 | 27.54 | 1,113 | 1,374 | 4,286 |

Real sites (Wikipedia, MDN, BBC, GitHub and others): 1.1 pages/s at 1, 4.6 at 4, 7.9 at 8, with no failures.

- The fixed 500 ms post-load wait was about 85% of a single render. It was replaced by the quiet wait; see [Quiet wait results](#quiet-wait-results).
- Each concurrent render adds a Chromium renderer process, about 120 MB at 32. Memory limits a box before CPU does.

### Quiet wait results

Measured on 19 October 2026 on the same Mac, home IP, headless bundled Chromium, `BROWSER_SERVICE_CONCURRENCY=8`, median of three renders after a warm-up. Before: fixed 500 ms wait and challenge checks on every page. After: quiet wait capped at 2,000 ms and hinted challenge checks.

| Page | Before | After |
|---|---|---|
| Local static page with a 1.5 s image | 569 ms | 253 ms |
| Local shell filled by an immediate `fetch` | 569 ms | 245 ms |
| Local shell filled by a `fetch` that starts after 100 ms and takes 700 ms | 570 ms, content missing | 1,089 ms, content present |
| example.com | 579 ms | 264 ms |
| Wikipedia article | 795 ms | 446 ms |
| MDN HTML reference | 666 ms | 835 ms |
| BBC News | 1,111 ms | 777 ms |
| GitHub repository page | 1,118 ms | 940 ms |
| 32 static renders, 8 at once | 12.2 pages/s | 25.0 pages/s |

- MDN is still loading scripts or changing its DOM after 500 ms, so the quiet wait runs longer than the old fixed wait did.
- Live checks through `pagelode` with headed Chrome: the scrapingcourse Cloudflare challenge (403 with `cf-mitigated`) still settled and returned content, the antibot challenge returned content in about 0.6 s, and `scripts/stealth-check.sh` passed. On 26 October 2026 its newer `storagePartitioning` check is red: Playwright launches Chrome with `ThirdPartyStoragePartitioning` disabled, with or without the memory settings.
- The scrapingcourse JavaScript-rendering page renders its products within the quiet wait (about 0.7 s), but the rendered page has only about 380 visible characters, so Go's classifier still calls it `needs_render`. That is a classifier threshold, not the wait.

### Memory measurements

Measured on 26 October 2026 on the same Mac, home IP, headless Google Chrome, 100 distinct sites sampled from `data/cc-10k.txt`, 16 renders at once. Memory is the summed RSS of the service and its child processes, which double-counts shared pages on macOS, so compare rows rather than reading absolute values.

Chrome settings, one persistent context, images, media, and fonts blocked:

| Setting | Pages loaded | Peak MB | Renderer processes at peak | MB after the last page closed |
|---|---:|---:|---:|---:|
| Chrome defaults | 93 | 5,906 | 35 | 1,575 |
| Service workers blocked | 93 | 5,422 | 31 | 1,166 |
| Site isolation off | 93 | 4,653 | 24 | 1,440 |
| `--renderer-process-limit=4` alone | 93 | 5,612 | 33 | 1,383 |
| All three (the service default) | 93 | 3,524 | 6 | 1,321 |

The renderer limit does little on its own because site isolation forces a process per site. Turning site isolation off changed no result of `scripts/stealth-check.sh`.

The service as Go calls it (4 identities, `block_resources`), before and after these defaults: peak 9,184 MB → 6,675 MB, 3 s after the last render 5,097 MB → 1,617 MB, and 115 MB once the idle close shut the four Chromes (`BROWSER_SERVICE_IDENTITY_IDLE_MS=5000` for the test). Wall time stayed at 63–64 s and the same pages loaded.

Lightpanda on the same 100 sites (`engine: "lightpanda"`, `timeout_ms` 10,000): 91 rendered, 26 s wall time against Chrome's 63 s, 1,471 MB peak for the service and 16 Lightpanda processes. The 9 failures were 2 unresolvable hosts, 1 refused connection, 1 TLS verification failure, 1 empty reply, 1 `BotChallenge`, and 3 pages (one a PDF) that had not loaded within 10 s.

End to end through `pagelode serve` (100 `/extract` calls, 16 at once): with Lightpanda first, Chrome rendered 6 pages instead of 16 and Lightpanda served 10. Both runs returned 89 `ok` results and the same content within 0.1% (542,561 against 543,241 characters). Of the 16 pages sent to Lightpanda, 6 went on to Chrome: 3 shells it left unrendered, 1 thin page, and 2 client-rendered apps where it found no more content than HTTP.

### Stealth and rendering

| Site | Plain HTTP | Headless bundled Chromium | Headed Chrome, hardened container |
|---|---|---|---|
| sannysoft fingerprint table | – | fail | pass (23/23) |
| browserscan bot detection | fail | fail (Robot) | pass (Normal) |
| deviceandbrowserinfo | – | fail (bot user agent) | pass in one run; no verdict in another (timing) |
| Cloudflare challenge (scrapingcourse) | blocked | blocked | pass |
| Antibot challenge (scrapingcourse) | blocked | blocked | pass |
| Crunchbase | blocked | blocked | pass |
| Indeed UK | 403 | blocked | pass |
| Zillow | thin | 403 | pass |
| G2 | 403 | 403 | 403 from a home IP; pass through a mobile proxy (see below) |
| Glassdoor | 403 | blocked | blocked |
| JavaScript-rendered pages (3 tests) | partial | pass | pass |

### DataDome through a mobile proxy

Same container, fresh identities, Evomi mobile IPs in each site's country, one sequential pass. DataDome was confirmed on each site from its `x-datadome` header and `datadome` cookie.

| Site | Proxy | Status | Title | Visible text | Time |
|---|---|---|---|---|---|
| leboncoin | FR | 200 | « velo » Toute la France - leboncoin | 10.0k chars | 6.7 s |
| seloger | FR | 200 | Petites annonces immobilières | 8.1k | 2.8 s |
| vinted | FR | 200 | Articles \| Vinted | 6.4k | 5.7 s |
| tripadvisor | GB | 200 | THE 10 BEST Hotels in London 2026 | 30.8k | 15.1 s |
| thefork | GB | 200 | TheFork – Book the best restaurants | 8.5k | 7.9 s |
| idealista | ES | 200 | Casas y pisos en Madrid — idealista | 30.8k | 8.5 s |
| allegro | PL | 200 | Rower - Niska cena na Allegro | 42.0k | 19.0 s |
| yelp | US | 200 | TOP 10 BEST Pizza in San Francisco, CA | 17.6k | 26.8 s |
| etsy | US | 200 | Ceramic mug - Etsy | 26.7k | 23.6 s |
| g2 | US | 200 | Best CRM Software: User Reviews | 56.8k | 22.9 s |

- Every DataDome site answered the first request with its device check (`rt:'i'`). Real headed Chrome on a mobile IP passed it without solving anything, and the identity kept the `datadome` cookie, so later pages loaded directly.
- Plain HTTP through the same mobile IPs got the slider captcha (`rt:'c'`) on every site; the browser from a home IP also got the captcha.
- CapSolver was never needed. The fallback is wired but not yet exercised end to end, and CapSolver only accepts Windows or Mac Chrome and Firefox user agents, so it is unlikely to work with the Linux container's user agent.

### Google search with clearance replay

PageLode with the container service, Evomi mobile proxies, and the former Go JavaScript renderer disabled, so every browser render already went to the service.

| Step | Path | Result | Time |
|---|---|---|---|
| First search | tls-client gets Google's JavaScript wall, then the browser renders (CapSolver solves `/sorry` when served) | Results | 7–17 s, up to 63 s with a slow solve |
| Next 47 searches, one session | `replay` | 45 with results, 2 blocked and re-harvested by the browser | 1.1–1.9 s each |
| Reproducibility run, rounds 1–3 (GB, GB, US), fresh identity and PageLode restart per round | 1 harvest + 15 replays per round | 46 of 48 searches returned results; every search after a successful harvest replayed | replays 1.1–1.9 s |

- Plain tls-client always receives Google's JavaScript wall (`emsg=SG_REL`); `fetch.Classify` now treats it as blocked.
- US T-Mobile IPs (`172.56.*`) received `/sorry` on every query; GB, IE, and AU IPs often did not.
- Result links are opaque `google.com/goto?url=` tokens. The `cite` element shows the host and a shortened path; the real URL needs one extra request per result.

### Google: which cookie the replay needs

Three fresh harvests (IE, GB, GB) replayed with one change at a time, two rounds each, the full session as a control at the start and end of every round. The control returned results 12 of 12 times.

| Variant | IE-1 | GB-0 | GB-2 (harvest hit `/sorry`) |
|---|---|---|---|
| Full session (control) | results | results | results |
| No cookies | wall | wall | wall |
| Drop `AEC` | results | results | results |
| Drop `SEARCH_SAMESITE` | results | results | results |
| Drop `__Secure-ENID` | wall | wall | wall |
| Only `__Secure-ENID` | results | results | `/sorry` |
| Only `AEC` | wall | wall | wall |
| Same cookie names minted by a plain HTTP request | wall | wall | wall |
| Plain headers (no browser headers) | results | results | results |
| No `sec-ch-ua` client hints | results | results | results |
| Older TLS profile (`Chrome_150`) | results | results | results |
| Drop `GOOGLE_ABUSE_EXEMPTION` | – | – | `/sorry` |
| Only `GOOGLE_ABUSE_EXEMPTION` | – | – | wall |

- **`__Secure-ENID` is the clearance.** It lives about 395 days; `AEC` and `SEARCH_SAMESITE` are not needed.
- **Only the browser-minted value works.** A plain HTTP request also receives `__Secure-ENID`, but that value still gets the wall. The browser's value is longer (about 370–410 characters), consistent with Google upgrading it once its page JavaScript runs.
- **Headers and TLS profile did not matter** in this test.
- **A harvest that solved `/sorry` also needs `GOOGLE_ABUSE_EXEMPTION`**, a short-lived cookie that must be sent together with `__Secure-ENID`.

Replaying only `__Secure-ENID` from other networks, three searches each:

| Session | Same IP | New IP, same country | New IP, other country | Home IP, no proxy |
|---|---|---|---|---|
| IE-1 (`80.233.x.x`) | results | results (another `80.233.x.x`) | `/sorry` | `/sorry` |
| GB-0 (`82.132.x.x`) | results | `/sorry` (`31.94.x.x`) | `/sorry` | `/sorry` |

The token worked from another IP in the same `80.233.x.x` range but not from a different GB range. This suggests it is bound to a network or IP range rather than one address, but two sessions are not enough to be sure, and a `/sorry` on a new IP may mean that IP was already flagged. Replay from the harvesting IP until this is measured further.

### Google: harvest and replay volume

One laptop-sized container, `BROWSER_SERVICE_CONCURRENCY=10`, Evomi mobile IPs in GB, IE, and AU, one identity per IP.

| Step | Result |
|---|---|
| Harvest 20 sessions, 8 at a time | 20 of 20 in 54 s (about 22 per minute); 3.5–41 s each, slower when `/sorry` was solved |
| Replay all 20 in parallel for 3 minutes, one search every 3 s per cookie | 677 of 728 searches returned results (93%), **3.76 searches/s**, 1–1.2 s latency on GB and IE, about 2.2 s on AU |
| Life of a cookie at that pace | 8 cookies never blocked; 10 blocked after 39–40 searches (about 2.5 minutes); 3 blocked early (after 0, 2, and 14) |
| Results page size | 617 KB decompressed, about 188 KB gzip-compressed (local estimate) |

- The block at about 40 searches is either a per-session count or a time window; this run cannot tell them apart because every cookie used the same pace.
- At 188 KB per search, 300 searches/s is about 4.9 TB of proxy traffic per day, which makes bandwidth the main cost at Serper-like volume ([Serper](https://serper.dev/) sells 50–300 queries per second at $1.00–$0.30 per 1,000).

### Google: AI Overviews

Measured on 25 October 2026 on a laptop without a PageLode proxy, harvesting and replaying from the same IP. `pagelode google` is built on these findings; see [Google search](google.md).

- **No separate endpoint.** `pagelode map endpoints` on an informational search found one data request, `ogads-pa.clients6.google.com/…/GetAsyncData` (account widget data). The AI Overview arrives in the `/search` HTML document; the only related traffic is `gen_204` telemetry with an `aio` parameter.
- **The visible part is cut short; the rest is deferred in the same document.** The overview's markup stops after a few sections at empty `<div id="sdh_…">` slots. Their HTML is in inline scripts in the same page, as `jsl.dh(this.id,'…')` and `jsl.dh("id","…")` calls with `\x3c`-escaped strings, which Google's JavaScript runs once the page is interactive; a browser on a fresh profile shows the cut-short version until the consent dialog is answered. Clicking "Show more AI Overview" with a real mouse sent only telemetry (`gen_204`, `client_204`, `play.google.com/log`). Filling the slots from those scripts gives the full overview from the replayed HTML.
- **Replay returns it.** A tls-client GET of `/search` with a browser-minted cookie returned 0.9–1 MB pages carrying the overview, including for queries the browser never ran. The same request without cookies got the JavaScript wall.
- **Locating it.** The overview sits in the `[data-scope-id="turn"]` ancestor of the `[role="heading"]` whose text is `AI Overview`. Google's class names are generated; do not select on them.

### Google: cookie pool measurements

Measured with throwaway mint and replay scripts (commit `16bdb8f`, since replaced by the pool in `pagelode google`) on the same machine and exit as above, headed Chrome.

- **Minting:** 10 of 10 cookies minted 2 at a time in 46 s (13 per minute), 2.4–10.5 s each with one 29 s outlier; `__Secure-ENID` 368–372 characters; a verification replay of a different query returned results for every one. No `/sorry` was served.
- **Replaying:** all 400 replays sent, cookies 1–5 every 3 s and 6–10 every 15 s at the same time, then a 3 s resume for four cookies stopped by timeouts.

| Measure | Result |
|---|---|
| Replays | 400 of 400 sent; 395 results pages, 5 JavaScript walls (`Google Search` title) |
| Cookies blocked | 5 of 10, every one on its 40th replay (41st search counting the browser's); the other 5 passed their 40th |
| Pace | 3 s and 15 s both reached 40: blocks came 6.5 to 16.4 minutes after minting, and cookie 10 lasted 13.7 minutes at 15 s without a block, so the limit tracks searches per cookie, not a time window |
| Timeouts | 4 cookies hit tls-client's 30 s timeout once mid-run (after 6, 24, 31, and 31 replays) and worked again on resume |
| AI Overviews | 340 of the 385 results pages measured in the summaries |

No cookie expired: `__Secure-ENID` is issued for about 395 days and `AEC` and `SEARCH_SAMESITE` for 180 days, so the block, not expiry, ends a cookie's use. `PAGELODE_GOOGLE_COOKIE_SEARCHES` defaults to 40 (the minting search plus 39 replays), one below the first block seen.

**Bulk minting from one IP** (`pagelode google --fill-pool 1000 --workers 4`, headless Chrome on Bun 1.4.4, same exit, the same evening after about 100 earlier mints): 304 cookies minted at 70–90 per minute without a failure, then Google answered `/sorry` (HTTP 429) to browser searches, and soon after to replays of already-minted cookies too. With `CAPSOLVER_API_KEY` set, the browser solver submitted reCAPTCHA answers for about 30 of those pages; Google rejected every one (HTTP 302 or 429 with no `GOOGLE_ABUSE_EXEMPTION`). The fill stopped after 33 failures in a row with 414 usable cookies in the pool. `/sorry` was a block on the IP, not on any one cookie, so a replay that hits it on the machine's own IP now fails the search and keeps every cookie; see [Google search](google.md#how-a-search-runs). How long the IP block lasts, and whether the stored cookies work again afterwards, is not yet measured.

**Bulk minting through Evomi mobile proxies** (`PAGELODE_PROXY_URL` with a GB `hardsession-{session}` placeholder, so each cookie gets its own mobile IP; `--workers 12`, first 370 attempts of a fill to 1000): 160 cookies minted at about 31 per minute, 43% of attempts. Of the failures, 140 were `/sorry` (HTTP 429) on mobile IPs Google had already flagged, 66 were Evomi tunnel failures (`ERR_TUNNEL_CONNECTION_FAILED`), and 4 timed out. Replays through a minted cookie's own proxy session returned results and AI Overviews. How long a mobile `hardsession` keeps its IP, and so how long such a cookie stays usable, is not measured.

**Replaying the Evomi pool**: each of 439 cookies replayed once, 100 at a time, through its own minted proxy session and headers: 339 results pages (77%), 60 `/sorry`, 40 proxy errors, no JavaScript walls, 12.6 replays per second, p50 1.5 s and p95 7.0 s. A follow-up request through every session to Google's `generate_204` succeeded for 435 of 439, so the errors were transient, and the 345 sessions that answered an IP check shared 258 exit IPs, so several cookies can sit behind one flagged mobile IP.

**Traffic**: a results page is about 806 KB of HTML and 245 KB gzip-compressed on the wire; the web-only page (`udm=14`) is 479 KB and 162 KB. Minting through Evomi mobile used about 1.2 MB per minted cookie including failed attempts, read from the account balance over 3 minutes. Evomi's balance lags by more than 20 seconds, so short balance readings are unreliable.

**Residential and pre-checks**: 30 of 31 mints through Evomi core residential (GB) got `/sorry`. A plain no-cookie request through 30 fresh mobile sessions got `/sorry` on only 3, against about 40% for browser mints, so a plain request does not predict which IPs Google will refuse the browser.

## Known gaps

| Site or area | Cause | Status or planned fix |
|---|---|---|
| Glassdoor | A Cloudflare challenge with a custom title (`Security \| Glassdoor`, URL `__cf_chl_rt_tk=`). Detection matched titles, so it returned the challenge page immediately | Fixed in detection on 19 October 2026: both the service and Go now detect the `__cf_chl_` URL and `cf-mitigated` header. Passing the challenge is not re-measured |
| nowsecure.nl | No longer a challenge page; a Turnstile-like element triggered a false positive and 45 s of clicking | Fixed on 19 October 2026: `.cf-turnstile` and the Turnstile iframe are no longer detection signals. Drop it from the stealth suite |
| DataDome captchas | Device checks pass; the slider captcha only appears for distrusted IPs or non-browser clients. CapSolver accepts only Windows or Mac user agents | Go now rotates the identity to a fresh IP after 2 blocks; exercise the CapSolver fallback on a Mac or Windows service |
| Late verdicts | Some pages fill in content after the page goes quiet or after the `settle_ms` cap | The quiet wait catches content loaded by requests and DOM changes; `wait_for` exists on renders and Go exposes it per request as `waitFor` / `--wait-for` |
| Signatures in two places | The service's challenge check was a weaker copy of Go's `fetch.Classify` patterns | Resolved: one `pkg/fetch/signatures.json` read by both; documents carry response headers and Go checks challenge signals before HTML patterns |
| Iframe content | `page.content()` returns the main frame only, so staff directories embedded in an iframe were lost | Rendered HTML now appends the body of up to 10 child frames on the same registrable domain (last two host labels) as `<section data-pagelode-frame="…">` before `</body>` |
| Browser closed at startup | A freshly launched identity occasionally died on its first page (`Target page, context or browser has been closed`) | Discard and retry once on a fresh browser within the same deadline |
| Identity rotation can hang | During the reproducibility run a `DELETE /v1/identities/:key` never returned, stalling the run after round 3 | Fixed on 21 October 2026: closing a browser is bounded at 15 s, then its process group is killed. Not re-measured on the Google run |
| One identity per PageLode proxy | PageLode sent no `identity`, so all its renders shared one browser and IP, and Go never rotated | Resolved: Go sends `pl-<hash>-g<generation>` keys and rotates after repeated blocks. A pool of identities per country remains future work |
| Identity browser relaunched under load | One render passing its hard deadline (for example a challenge page that never clears) closed the identity's shared Chrome under every other render, then relaunched it on the same profile while the old one was still closing: `ProcessSingleton` launch failures, `Target page, context or browser has been closed`, and renders stuck behind a failed launch | Fixed on 21 October 2026 (see the **Launches** bullet under [Identities and rotation](#identities-and-rotation)). 240 renders at once, concurrency 16, one identity, local fixture with 20 never-clearing challenge pages and 10 never-answering pages, `timeout_ms` 15,000, two runs before and one after: 169–173 succeeded before, 210 after; `ProcessSingleton` 11–21 → 0; closed context 15–17 → 0; Chrome launches 3 → 1; normal pages failed 34–37 of 190 → 0 |
| Service exits on a browser dying under open pages | When a Chrome dies under open pages, Patchright can reject internally (`Network.setCacheDisabled: … session closed`) and the runtime exits on the unhandled rejection. Seen once on Bun while the deadline still closed shared browsers; Node also exits on an unhandled rejection by default | Open: the service no longer closes a browser that renders are using, but a real Chrome crash can still take the service down |
| Service crashes after about a dozen Chrome launches | Bun before 1.4 double-closes the extra stdio pipes Patchright gives Chrome (`--remote-debugging-pipe`), so a later launch throws `Failed to connect` (`ENOENT`) in `#createStdioObject` outside any `catch` and the process exits ([oven-sh/bun#30443](https://github.com/oven-sh/bun/issues/30443)). On Bun 1.3.5 `pagelode google --fill-pool`, which launches one Chrome per cookie, crashed the service after 10 to 15 mints every time | Gone since 26 October 2026: the service runs on Node, which Patchright targets. 60 renders on 60 fresh identities, 4 at a time, on Node 22.21, launched 60 Chromes without a failure |

## Next steps

1. Re-check the startup failure now that relaunches are serialised; repeat the 10-round Google reproducibility run, which also exercises Go's `/sorry` solver and identity rotation.
2. Expose `wait_for` and `settle_ms` per extraction request.
3. Google search: `pagelode google` covers result parsing, AI Overviews, a cookie pool, and `/goto` resolution ([Google search](google.md)); an identity pool per country remains.
4. Re-measure the CapSolver Cloudflare fallback now that it fetches the solved page over tls-client.
5. Update the production deployment (`hetzner-infra/apps/pagelode/compose.yaml`), which still runs the old single container.
