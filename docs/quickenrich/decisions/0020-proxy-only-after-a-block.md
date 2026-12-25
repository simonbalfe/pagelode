# Company sites are fetched direct; the proxy is a fallback after a block

Status: Accepted

## Context

* **The proxy was all or nothing**: with `PAGELODE_PROXY_URL` set, every plain fetch and every browser render of every company site went through it. Setting the residential proxy on both servers would have sent every page of a 10k or 30M run through paid traffic, though most small business sites do not block a direct fetch.

## Decision

* **Direct first**: every company site is fetched and rendered without the proxy.
* **Proxy after a block**: when a fetch or render is classified `blocked` and a proxy is set, the host is marked (`browser.Identities.Escalate`), that stage runs once more through the proxy, and every later fetch and render of the host uses it.
* **Unchanged**: the Meta ad library always uses `PAGELODE_AD_LIBRARY_PROXY`; CapSolver runs only on blocked pages and keeps its own proxy.

## Consequences

* Proxy traffic is paid only for sites that block a direct request.
* A blocked site costs one extra direct attempt before the proxy.
* The marked-host list lives in memory per process, capped at 100,000 hosts; a restart starts every host direct again.
* Errors and rate limits (`retryable`) do not switch to the proxy; only a `blocked` verdict does.

## Options considered

* **Proxy on every request**: rejected; pays for traffic that does not need it.
* **No proxy for company sites**: rejected; blocked sites would stay blocked.
* **Direct first, proxy after a block** (chosen).
