---
okf_version: "0.2"
---

# Using PageLode

* [CLI reference](cli.md) - Commands, flags, defaults, and exit statuses of the pagelode CLI, covering extract, batch, check, map, emails, google, profile, and serve.
* [HTTP API](api.md) - Endpoints, request fields and response shape of the pagelode serve HTTP API and their CLI equivalents.
* [Configuration](configuration.md) - Environment variables for the PageLode Go service and browser service, plus Postgres, proxy sessions, CapSolver, Cloudflare, and protected domains.
* [Using PageLode as a library](library.md) - Overview of PageLode's importable Go packages under pkg/ with an example of fetching a page.

# Features

* [Domain checks](check.md) - How pagelode check and POST /check triage a domain as live, dead, parked, placeholder, blocked, or redirected, and detect Cloudflare, anti-bot vendors, JavaScript rendering, language, English versions, and technologies.
* [Site mapping](map.md) - How pagelode map and POST /map discover a site's page URLs, sample and deduplicate crawls, and report templates and endpoints.
* [Endpoint discovery](discovery.md) - How map endpoints and POST /discover capture page traffic or HAR input and report endpoints, protocols, auth, pagination, and profiles.
* [Email finding](emails.md) - How pagelode emails and POST /emails crawl a site for published addresses, including limits, render modes, bulk input, and profiles.
* [Google search](google.md) - How pagelode google mints browser cookies, pools and replays them over HTTP, parses results and AI Overviews, plus no-browser research findings.
* [Batch scraping](batch.md) - How extract batch runs two-stage bulk extraction on River job queues in Postgres, with flags, status states, output files and measurements.

# How it works

* [PageLode architecture](architecture.md) - Internal design of PageLode covering the request lifecycle, loaders, browser service boundary, classification, extraction, concurrency and deployment.
* [Browser routing](browser-routing.md) - Rule-by-rule account of how PageLode classifies responses and decides when extraction and email loading escalate to the browser service.
* [Browser service](browser-service.md) - How the Node and Hono browser service renders pages, manages identities, sessions, and profiles, and exposes its HTTP and CDP API.

# Decisions

* [Browser stack decision](browser-stack-decision.md) - Why every browser runs in the Node browser service, why Chromedp was removed, and when a Go-native stealth tier or Camoufox would be justified.

# Research

* [Browser stage performance](browser-performance.md) - Measurements of browser-stage throughput and bottlenecks from a 10,000-URL Common Crawl run, capacity estimates, and a Lightpanda evaluation.
* [Cloudflare status](cloudflare-status.md) - How PageLode passes Cloudflare challenges with Patchright and CapSolver, with test results, requirements, and known gaps.
* [Comparison with Jina Reader, Firecrawl, and Context.dev](comparison.md) - Reliability, speed, and content coverage of PageLode against Jina Reader, Firecrawl, and Context.dev over a 100-URL set, and the fixes it prompted.
* [What PageLode can take from Katana](katana.md) - Review of ProjectDiscovery's Katana crawler and which of its crawling and endpoint-discovery ideas PageLode has adopted or should adopt.

# Plans

* [PageLode roadmap](roadmap.md) - Current feature status and prioritised plan for expanding PageLode into a general scraping service with sessions, crawling, extraction, and jobs.
* [Known extraction issues](known-issues.md) - Open extraction problems found in the 26 October 2026 Common Crawl run and replay, with the evidence for each and the next step to take.
* [PageLode beyond Markdown extraction](generalization-plan.md) - Implementation direction for growing PageLode into a structured scraping service, from discovery through recipes, crawling, storage, and agent access.
* [OpenExtract → PageLode rewrite plan](migration.md) - Phased plan, architecture, and acceptance gates for replacing OpenExtract with the Go-first PageLode service.
