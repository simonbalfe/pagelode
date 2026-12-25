# Browser service

Node render service (Hono, Patchright and Lightpanda) that the Go fetch orchestrator calls only when a plain HTTP fetch is not enough. Copied from PageLode and since diverged; edit freely. Runs as the GHCR image `pagelode-quickenrich-browser` (compose service `browser`), or locally with `make run-browser`.

## Structure

### `browser-service/src/`

- `server.ts`: entry point. Loads config, kills orphan browsers, wires the services, serves HTTP and WebSockets, and shuts down within 25 s on a signal. An uncaught exception or unhandled rejection shuts the service down, except a Patchright rejection for a closed target or session ("Protocol error (", "Target closed", "session closed"): those come from pages that close mid-command inside Patchright, fail only their own render, and are logged as `unhandled_rejection_survived`.
- `app.ts`: the Hono app. `GET /healthz` is open; everything under `/v1` needs the bearer token, a body under 1 MB, and answers 503 while stopping. Unmatched paths serve `public/`.
- `config.ts`: every `BROWSER_SERVICE_*` setting, read only here from the environment.
- `render/`: `POST /v1/render`, one page render.
  - `routes.ts`: the route.
  - `schema.ts`: the request (engine, url, timeouts, cookies, proxy, capture, explore, scroll, answer, toggles, profile, identity) and the result types.
  - `renderer.ts`: picks the path: Lightpanda, a named profile, or a pooled identity; enforces the deadline and retires a wedged browser. A render abandoned past its deadline keeps a rejection handler, so its late failure cannot crash the service.
  - `page.ts`: the Patchright render itself: blocks assets on request, navigates, settles, injects a solved captcha answer, scrolls, explores, inlines same-site frames, captures HTML, cookies and headers.
  - `lightpanda.ts`: renders with the Lightpanda binary (`BROWSER_SERVICE_LIGHTPANDA_PATH`).
  - `challenge.ts`, `datadome.ts`, `widget.ts`: waits out Cloudflare and DataDome challenges and detects widget challenges (reCAPTCHA v2/v3, hCaptcha, Turnstile), reporting the one that remains.
  - `activity.ts`: tracks in-flight requests so the page settles on network idle.
  - `capture.ts`: records network traffic when `capture` is set.
  - `explore.ts`: clicks safe toggles, next and load-more controls and records the pages reached (the `explore` option).
  - `scroll.ts`: scrolls to load lazy content (the `scroll` option).
  - `toggles.ts`: clicks pricing monthly and yearly toggles and returns each variant (the `toggles` option).
  - `replay.ts`: the headers and cookies the Go side replays on later plain fetches.
- `identities/`: `GET /v1/identities`, `GET /v1/identities/:key/clearance`, `DELETE /v1/identities/:key`.
  - `pool.ts`: the identity pool: one persistent browser per key (proxy session), leased per render, retired when wedged.
  - `routes.ts`: the routes.
- `sessions/`: `POST`, `GET` and `DELETE /v1/sessions`, live browsers for manual use over the DevTools protocol.
  - `sessions.ts`: session lifecycle and expiry.
  - `devtools.ts`: debugging ports and the WebSocket relay behind `cdp_url`.
  - `schema.ts`, `routes.ts`: request and routes.
- `browser/`: `launch.ts` (launches Chrome with a profile and proxy), `persona.ts` (timezone, country and languages from the proxy's exit IP), `reap.ts` (kills orphan browsers and clears stale profile locks).
- `profiles/`: `store.ts` (named profile directories and their cookies), `locks.ts` (one render or session per profile).
- `shared/`: `errors.ts` (`ServiceError` and its codes), `http.ts` (token check), `limiter.ts` (concurrency and queue limit), `log.ts` (JSON logs when `BROWSER_SERVICE_DEBUG`), `schemas.ts` (shared Zod fields).

### Other files

- `public/`: a small operator page for renders and sessions.
- `Dockerfile`, `docker-entrypoint.sh`, `desktop/`: the image runs Chrome headed on Xvfb with Fluxbox and a null PulseAudio sink.
- `package.json`: `npm run dev`, `npm start`, `npm run check` (`tsc`, part of `make check`).

## Architecture

```
Go crawler (internal/fetch, internal/browser)
  -> POST /v1/render   engine=lightpanda first, then chrome
       -> Renderer -> Lightpanda binary
                   -> identity pool -> Patchright Chrome (proxy session, persona)
  <- HTML, cookies, replay headers, toggle variants
```

- The Go orchestrator decides when to render and in what order ([browser order](../docs/guides/GUIDE_PIPELINE.md#browser-order)); this service only renders.
- One identity is one browser with one proxy session; the Go side rotates `PAGELODE_BROWSER_IDENTITIES` keys and deletes one that gets blocked. A render has no proxy until its host was blocked once (ADR 0020).
- `BROWSER_SERVICE_CONCURRENCY` and `BROWSER_SERVICE_LIGHTPANDA_CONCURRENCY` cap renders; `BROWSER_SERVICE_MAX_WAITING` caps the queue.

## More detail

- [Pipeline](../docs/guides/GUIDE_PIPELINE.md): when the crawler renders and with which engine.
- [Deployment](../docs/guides/GUIDE_DEPLOYMENT.md): the image and its compose service.
- [Architecture](../docs/guides/GUIDE_ARCHITECTURE.md): how the runtimes connect.
