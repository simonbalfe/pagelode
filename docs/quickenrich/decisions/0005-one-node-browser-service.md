# Every browser runs in one Node browser service; the Go side drives none

Status: Accepted

Date: 2026-10-19 (made in PageLode, inherited by the fork).

## Context

* **Headless Chrome failed bot checks**: headless Chrome failed every bot check; headed Google Chrome on Xvfb with fonts, audio and WebGL passed. That environment needs its own container.
* **Two browser stacks**: PageLode ran Patchright as a Node child process inside the Go container and also drove Chrome from Go with Chromedp, the most detectable loader (`navigator.webdriver` true, `Runtime.enable` leak, wrong platform).

## Decision

* **One Node service owns every browser**: `browser-service/` renders with Patchright Chrome (and later Lightpanda, [0006](0006-lightpanda-before-patchright.md)); the Go fetch orchestrator calls it over HTTP only when a plain fetch is not enough.
* **Go is browserless**: Go keeps HTTP, classification, routing, clearances and CapSolver. Chromedp is gone.
* **Both sides read one signature file**: `signatures.json` is the single list of anti-bot markers.

## Consequences

* Browser capacity scales apart from the crawler: the `browser` compose service sits beside `api` with its own CPU and memory limits.
* Renders got faster once the service stopped waiting a fixed 500 ms: 12.2 to 25.0 pages a second on 32 static renders.
* Running the crawler without the service is not supported; JavaScript-only sites need it.

## Options considered

* **A Go-native stealth browser (chromedp, rod or raw CDP)**: rejected; stealth on a server is mostly the environment, which a Go browser needs too, and the service's identities, profiles and challenge waits would be rebuilt.
* **Keep Chromedp for unprotected shells**: rejected; removed at Simon's request.
* **Camoufox**: only if a target blocks headed Chrome on a good proxy.
* **One Node service** (chosen).

## Evidence

* `768e30d` "Move Patchright into a standalone browser service" (2026-10-18).
* `2d64516` "Move every browser into the browser service" (2026-10-19).
* `docs/browser-stack-decision.md` in PageLode, removed in `10d2a76`: stealth measurements per driver.
