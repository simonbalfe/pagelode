# PageLode

PageLode extracts clean Markdown, maps a site's page URLs, discovers the data endpoints behind web pages, finds published email addresses, and returns Google search results with the AI Overview.

Each page loads through a waterfall: replay a stored clearance, try a browser-like HTTP request, render JavaScript shells in the lightweight Lightpanda browser, and only render in a real browser (Patchright Chrome) when the page needs more or is blocked. Both browsers run in the Node `browser-service/`. Optional CapSolver handles challenges that remain. See [architecture](docs/architecture.md).

## Quick start

You need Go and Node 22.19 or newer. On macOS and Windows the browser service uses Google Chrome, so install Chrome as well. `make setup` also downloads Lightpanda to `bin/lightpanda`.

```sh
make setup
make build
make run-browser   # in a second terminal
./bin/pagelode example.com
```

## CLI

| Command | What it does | Output |
|---|---|---|
| `pagelode <URL>` / `extract` | Load one page and clean it | Markdown, or `--json` with links and loader attempts |
| `extract batch` | `extract` for millions of URLs across many machines | Gzipped JSONL; queue in Postgres |
| `check` | Triage a domain: live, dead, parked, placeholder, blocked, or redirected; Cloudflare, anti-bot, JS rendering, language; `--tech` adds detected technologies | Summary lines, or `--json` with evidence |
| `map` | List a site's pages, page templates, and script endpoints | One URL per line, or `--json` |
| `map endpoints` | Find the data endpoints behind a page | JSON report |
| `emails` | Find published email addresses on a site; `--addresses` adds postal addresses and phones; `--input` for a list of sites | One address per line, JSON with `--addresses`, or Postgres (`PAGELODE_DATABASE_URL`) with `--input` |
| `google` | Search Google; `--ai-overview` adds the AI Overview, `--fill-pool` stocks browser-minted cookies so searches replay over plain HTTP | Overview and numbered results, or `--json` |
| `profile login` | Save a signed-in browser for `--profile` | Named profile |
| `serve` | Run the same operations as an HTTP API | API on `PORT` (default `8083`) |

```sh
pagelode example.com
pagelode check --tech getfreshoffers.com
pagelode map --json example.com
pagelode map endpoints https://example.com/listings
pagelode emails example.com
pagelode emails --input sites.txt
pagelode google --ai-overview why is the sky blue
```

A typical workflow: `map` the site to find its page types, `extract` a sample of each, `map endpoints` on the interesting ones, then `emails` for contacts.

Run `pagelode help <command>` for every flag. Settings come from environment variables; see [configuration](docs/configuration.md).

## Docker

```sh
BROWSER_SERVICE_TOKEN=change-me docker compose up --build
```

Starts the API on `8083`, the browser service on `127.0.0.1:8090`, and Postgres for learned routes, clearances, and `emails --input` results. See [deployment](docs/architecture.md#deployment-model).

## Documentation

- [CLI reference](docs/cli.md): every command, flag, and exit status
- [HTTP API](docs/api.md)
- [Domain checks](docs/check.md): status, parking, redirects, anti-bot, language, and technology detection
- [Site mapping](docs/map.md)
- [Endpoint discovery](docs/discovery.md)
- [Email finding](docs/emails.md)
- [Google search](docs/google.md): browser-minted cookies replayed over HTTP, measured cost against Serper, and browserless findings
- [Batch scraping](docs/batch.md)
- [Configuration](docs/configuration.md)
- [Using PageLode as a library](docs/library.md)
- [Architecture](docs/architecture.md)
- [Browser service](docs/browser-service.md)
- [Browser stage performance](docs/browser-performance.md): measurements, capacity estimate, Lightpanda evaluation
- [Comparison with Jina Reader, Firecrawl, and Context.dev](docs/comparison.md): reliability, throughput, and content gaps on 100 URLs
- [Contact pages bench](docs/contact-pages-bench.md): Kai's contact-extraction bench against Jina, failure causes, and a local reproduction
- [Browser routing](docs/browser-routing.md)
- [Browser stack decision](docs/browser-stack-decision.md)
- [Cloudflare fallback status](docs/cloudflare-status.md)
- [What PageLode can take from Katana](docs/katana.md)
- [Roadmap](docs/roadmap.md)
- [OpenExtract migration plan](docs/migration.md)
- [Plan beyond Markdown extraction](docs/generalization-plan.md)

## Scope

PageLode supports HTML, text, and PDF pages (PDF text needs `pdftotext` from poppler-utils). It does not guarantee access to protected websites; the CapSolver fallback needs an API key and a sticky authenticated proxy. Use it responsibly and follow applicable terms, robots policies, and laws.

## Development

```sh
make check   # Go tests, race detector, vet, browser-service type check
make smoke   # end-to-end HTTP and browser paths against local fixtures
```

## License

MIT
