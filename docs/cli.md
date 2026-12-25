---
type: Reference
title: CLI reference
description: Commands, flags, defaults, and exit statuses of the pagelode CLI, covering extract, batch, check, map, emails, google, profile, and serve.
tags: [cli, usage]
sources:
  - resource: ../internal/cli/
    title: CLI package
  - resource: ../cmd/pagelode/
    title: CLI entry point
generated: { by: human:simon, at: 2026-10-26T04:26:53Z }
---
# CLI reference

```text
pagelode [--json] <URL>
pagelode extract [--json] <URL>
pagelode extract batch import [--database <postgres-url>] <file|->
pagelode extract batch run [--http-workers 1000] [--browser-workers -1] [--out data/pages] [--until-empty] [--progress-interval 10s]
pagelode extract batch status | retry [--state failed|dead]
pagelode check [--tech] [--english] [--no-render] [--json] <URL>
pagelode map [--limit 500] [--max-duration 30s] [--depth 2] [--render never] [--explore] [--include <path>] [--exclude <path>] [--subdomains] [--types] [--json] <URL>
pagelode map endpoints [--wait-ms 1500] [--profile <name>] [--stealth] [--scripts] [--verbose] <URL>
pagelode map endpoints --har <capture.har> [--scripts] [<URL>]
pagelode emails [--max-pages 20] [--max-emails 100] [--max-duration 30s] [--render auto] [--profile <name>] [--addresses] [--verbose] <URL>
pagelode emails --input <file|-> [--database <postgres-url>] [--workers 32] [--max-pages 8] [--max-emails 50] [--max-duration 20s] [--render never] [--addresses]
pagelode google [--ai-overview] [--json] <query>
pagelode google --fill-pool <n> [--workers 4] [--stop-after-failures 30]
pagelode profile login <name> <URL>
pagelode serve
pagelode version
pagelode help [command [subcommand]]
```

Put options before the URL. A bare domain such as `example.com` is accepted wherever a URL is. Every command reads its settings from environment variables; see [configuration](configuration.md) for proxies, browser mode, CapSolver, limits, and the Postgres database. Without `PAGELODE_DATABASE_URL`, learned routes and clearances last only for one process.

## Built-in help

```sh
pagelode help
pagelode help map
pagelode map endpoints --help
```

`pagelode help` lists every command; `pagelode help <command>` and `pagelode <command> --help` print that command's description, usage, subcommands, examples, and every flag with its type and default. Help never loads configuration or contacts the browser service. `pagelode --version` prints the version.

## `pagelode extract`

Loads one page through the waterfall and prints clean Markdown. `pagelode <URL>` is shorthand for `pagelode extract <URL>`.

| Option | Default | Effect |
|---|---|---|
| `--json`, `-j` | off | Print the complete result: content, title, links, provider, every loader attempt, the plain HTTP `redirectChain`, and any toggle `variants` |
| `--max-chars` | 12000 | Maximum Markdown characters returned; longer content is cut and ends with `[truncated]`. `0` returns the whole page. Negative values are rejected. `extract batch` always uses the default |
| `--mode` | `auto` | `auto` returns the whole cleaned page (navigation, asides, and page-level headers and footers removed), falling back to the main article only when cleaning removed it; `article` always returns only the main article; `full` always returns the whole cleaned page. Unknown values are rejected |
| `--scroll` | `0` | Scroll the page up to this many screens (0 to 50) in the browser so lazily loaded sections appear. `0` leaves the page unscrolled. It only affects pages rendered in the browser |
| `--engine` | `auto` | `auto` tries HTTP first and renders only when needed; `http` never renders and reports `needs_browser`; `browser` always renders and skips HTTP. Unknown values are rejected |
| `--wait-for` | none | CSS selector the browser waits up to 10 s for before reading a rendered page. It only affects pages rendered in the browser |
| `--image-alt` | off | Write each image that has alt text as `[img: alt]` inline instead of a Markdown image |
| `--keep-chrome` | off | Append the page header and navigation text as `## Header` and the footer text as `## Footer` after the content, pieces joined with ` \| `, instead of dropping them. The sections are added after `--max-chars` truncation, so a long page keeps them, and contacts they hold are not repeated under `## Contacts outside the main content` |
| `--toggles` | off | Skip HTTP and render in the browser, click the page's monthly/annual style switch, and return each state as a variant (`label`, `content`); see [toggle capture](browser-service.md#toggle-capture). The text output prints each variant under `## Variant: <label>`. Toggled renders are not remembered as the host's route. Rejected with `--engine http` |
| `--block-assets` | off | When the page is rendered in the browser, skip images, fonts, media, and requests to video hosts (YouTube, Vimeo, Wistia, and others) for every render, including scrolled and toggled ones. Scripts, stylesheets, and data requests still load. `PAGELODE_BROWSER_BLOCK_ASSETS=true` turns it on for every command; see [asset blocking](browser-service.md#asset-blocking) |
| `--tech` | off | Add a `tech` array of detected technologies (`name`, `category`, `confidence`, `evidence`) to the JSON result; implies `--json`. See [technology detection](check.md#technology-detection) |

### `pagelode extract batch`

Extracts millions of URLs: queues them as River jobs in Postgres (`PAGELODE_DATABASE_URL` or `--database`) and scrapes them with any number of `extract batch run` processes. Each URL is loaded over HTTP first; only pages that need a browser go to the browser stage, which spreads renders over every `PAGELODE_BROWSER_URL` node. A full or unreachable browser snoozes the job without using an attempt. Every subcommand fails without a database URL.

| Subcommand | Effect |
|---|---|
| `import <file\|->` | Add URLs or domains, one per line; URLs already queued or finished are counted as duplicates |
| `run` | Scrape until interrupted, or until no job is left with `--until-empty` |
| `status` | Count URLs per stage (`http`, `browser`) and state (`pending`, `running`, `retrying`, `done`, `dead`, `failed`) |
| `retry` | Queue every `failed` (default) or `dead` (`--state dead`) URL again in its own stage |

See [batch scraping](batch.md) for `run` flags and the output files.

## `pagelode map`

Lists the page URLs of one site, one per line. See [site mapping](map.md) for crawl behavior and the JSON report.

| Option | Default | Effect |
|---|---|---|
| `--limit` | `500` | Maximum URLs, 1–5000 |
| `--max-duration` | `30s` | Time budget, 1s–2m |
| `--include` | all | Keep only URLs whose path matches this pattern, such as `/blog/*`; `*` matches any characters. Repeatable |
| `--exclude` | none | Drop URLs whose path matches this pattern. Wins over `--include`. Repeatable |
| `--subdomains` | off | Also include subdomains of the site |
| `--depth` | `2` | Link levels to follow from the start page, 1–5 |
| `--render` | `never` | `never`, `auto`, or `always`: when pages load in the browser service |
| `--explore` | off | Scroll and click safe controls on the start page to reveal links; needs `--render auto` or `always` |
| `--block-assets` | off | Skip images, fonts, media, and video hosts in browser renders, including `--explore`; see [asset blocking](browser-service.md#asset-blocking) |
| `--types` | off | Pick the best `about`, `team`, `products_services`, `contact`, `pricing`, `careers`, and other typed pages from the start page's links, falling back to sitemap URLs. Prints `type<TAB>url` lines instead of the URL list; with `--json` the report gains `pages`. See [page types](map.md#page-types) |
| `--json`, `-j` | off | Print the report: each URL with its `source` (`sitemap`, `page`, `link`, `rendered`, or `explore`) and `lastModified`, plus `endpoints` (with `endpointMethods` where a call site names the method), `templates`, crawl counts, and warnings |

### `pagelode map endpoints`

Captures one page's network traffic in the browser service and prints a JSON report of its data endpoints. See [endpoint discovery](discovery.md) for the report format.

| Option | Default | Effect |
|---|---|---|
| `--wait-ms` | `1500` | Longest wait for network activity after page load, 100–10000 ms; ends earlier when the page goes quiet |
| `--profile` | none | Use a saved signed-in browser profile |
| `--stealth` | off | Refuse to run unless `PAGELODE_PROXY_URL` is set. Every capture already uses the Patchright browser service |
| `--verbose` | off | Include request evidence, matching scores, and loading details |
| `--har` | none | Analyze a HAR file instead of opening a browser. An optional URL names the page it came from |
| `--scripts` | off | Also scan the page's JavaScript and list endpoints it references but the capture did not call as unverified `scriptEndpoints`. With `--har`, only script bodies in the HAR are scanned |

## `pagelode check`

Triages one domain: whether it is live, dead, parked, a placeholder, blocked by a bot wall, or redirected to an unrelated site, with its final URL, redirect type, Cloudflare, anti-bot vendor, JavaScript rendering, language, and DNS. See [domain checks](check.md).

| Option | Default | Effect |
|---|---|---|
| `--tech` | off | Also detect the technologies the home page uses: CMS, CDN, analytics, chat, cookie consent, ecommerce, buy-now-pay-later, booking, video, captcha, and anti-bot |
| `--english` | off | When a live site is not in English, look for its English version through `hreflang` links and `/en/`, and report `englishUrl` |
| `--no-render` | off | Never load the site in the browser service. JavaScript rendering stays unknown when the plain page looks like a shell |
| `--block-assets` | off | Skip images, fonts, media, and video hosts when the site is rendered; see [asset blocking](browser-service.md#asset-blocking) |
| `--json`, `-j` | off | Print the full report with every evidence entry |

```sh
pagelode check example.com
pagelode check --tech --json example.com
pagelode check --english --no-render example.de
```

## `pagelode emails`

Crawls one site and prints one published email address per line. With `--input`, it crawls a list of sites in parallel and writes the results to Postgres instead. See [email finding](emails.md) for crawl behavior and the report format.

| Option | Default | `--input` default | Effect |
|---|---|---|---|
| `--input` | none | | File with one URL or domain per line, or `-` for standard input. Invalid and duplicate lines are skipped |
| `--database` | | `PAGELODE_DATABASE_URL` | Postgres URL that stores the results; required with `--input`, which fails without it |
| `--workers` | | `32` | Sites crawled in parallel, 1–512; needs `--input` |
| `--max-pages` | `20` | `8` | Pages to visit per site, 1–100 |
| `--max-emails` | `100` | `50` | Stop a site after this many unique addresses, 1–1000 |
| `--max-duration` | `30s` | `20s` | Crawl time budget per site, 1s–2m |
| `--render` | `auto` | `never` | `auto` uses a browser only when needed, `never` stays on HTTP, `always` renders every page |
| `--profile` | none | not allowed | Use a saved signed-in browser profile; every page loads in Patchright |
| `--addresses` | off | off | Also extract postal addresses, phone numbers, location counts, and store locators from home, contact, about, and location pages; prints the full JSON report |
| `--verbose`, `--json`, `-j` | off | not allowed | Print the full JSON report: sources, page outcomes, and crawl details |

With `--input`, the `pagelode.email_sites` table holds one row per crawled site with its outcome, page counts, duration, any error, `--addresses` results as JSON in `contacts`, and when it was scraped, and the `pagelode.email_addresses` table holds one row per address and source page. Sites already in `email_sites` are skipped, so interrupting with Ctrl-C and rerunning resumes. Delete a site's row from `email_sites` (its addresses go with it) to crawl it again.

## `pagelode google`

Prints Google's organic results for the query: position, title, destination URL, and snippet. Words after the flags form the query, so quoting is optional. Google's `google.com/goto` links are resolved to the destination URLs.

| Flag | Default | Description |
|---|---|---|
| `--ai-overview` | off | Also return the AI Overview as Markdown with its sources, printed before the results |
| `--json` | off | Print `query`, `results`, `aiOverview` (with `--ai-overview`), and `provider` (`replay` or `patchright`) |
| `--fill-pool` | `0` | Instead of searching, mint cookies in the browser until the pool holds this many usable ones. Needs `PAGELODE_DATABASE_URL`; takes no query |
| `--workers` | `4` | Browser searches at once with `--fill-pool` |
| `--stop-after-failures` | `30` | With `--fill-pool`, stop after this many failed mints in a row; failures other than a rate-limited IP wait 5 s first |

Searches replay a pooled Google cookie and use the browser service only to mint one; see [Google search](google.md). `--fill-pool` stocks the pool ahead of time, so later searches never wait for the browser; progress goes to standard error and Ctrl-C stops it.

```sh
pagelode google best coffee london
pagelode google --ai-overview why is the sky blue
pagelode google --json --ai-overview 'how do tides work'
pagelode google --fill-pool 1000
```

## `pagelode profile login <name> <URL>`

Opens a visible browser session on the browser service at the URL and prints its CDP URL. The session lasts up to one hour. Sign in in that window, then press Enter in the terminal to save the profile under `<name>` and close the session. Use it later with `--profile <name>` on `map endpoints` or `emails`. The browser service stores profiles in `BROWSER_SERVICE_PROFILES_DIR`.

```sh
pagelode profile login account https://example.com/login
pagelode map endpoints --profile account example.com
pagelode emails --profile account https://example.com/directory
```

## `pagelode serve`

Starts the HTTP API on `PORT` (default `8083`). See [HTTP API](api.md).

## Exit status

`0` on success. `1` on any error, including a failed extraction or an endpoint capture whose outcome is not `ok`. The JSON output is still printed before a failed `--json` extraction or endpoint capture exits. `check` exits `0` whatever the site's status, and `1` only for invalid input or a timeout. `emails` exits `0` on a partial crawl and `1` only when every page failed. `map` exits `1` only when it found no URL and could not load the site. `google` exits `1` when Google returned neither results nor an AI Overview, after printing the `--json` result.
