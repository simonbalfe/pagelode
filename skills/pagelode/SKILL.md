---
name: pagelode
description: >-
  Use the installed PageLode CLI to extract Markdown from URLs, discover a
  page's data endpoints, analyze HAR captures, or find published email
  addresses, including discovery and email crawls with saved authenticated
  profiles. Use when the user requests PageLode or these website scraping
  operations; not for general web search or mailbox verification.
targets:
  - '*'
---
# PageLode

Use `pagelode` on PATH. CLI operations do not require the HTTP API, but browser-rendered operations need the PageLode browser service (`PAGELODE_BROWSER_URL`, default `http://127.0.0.1:8090`).

Source and maintained documentation live at `~/workspace/dev/projects/personal/pagelode`. Check `pagelode help` for the installed commands. Place command options before the URL. Bare domains default to HTTPS.

## Choose the operation

| Need | Command | Default output |
|---|---|---|
| Read a known page | `pagelode extract <URL>` | Clean Markdown |
| Inspect extraction metadata | `pagelode --json <URL>` | Complete extraction JSON |
| Find data endpoints behind one page | `pagelode map endpoints <URL>` | JSON without detailed evidence |
| Analyze recorded traffic offline | `pagelode map endpoints --har <file>` | Discovery JSON |
| List a site's pages | `pagelode map <URL>` | URL list |
| Find published email addresses | `pagelode emails <URL>` | One unique address per line |

Keep email results to the addresses unless the user requests sources or diagnostics. Use `--verbose` with `emails` for the complete JSON report, or with `map endpoints` for sanitized request evidence, matching scores, and loading attempts.

## Find emails

```sh
pagelode emails example.com
pagelode emails --max-pages 10 --max-emails 50 --max-duration 15s example.com
pagelode emails --verbose example.com
```

The crawler prioritizes contact, team, and directory pages, uses bounded sitemap discovery, and inspects full HTML and captured JSON. Defaults are 20 pages, 100 addresses, and 30 seconds. `--render never` uses HTTP only; `--render always` also captures JavaScript-loaded contacts when HTTP already finds addresses. The default `auto` favors the fast HTTP result.

Scope includes the input hostname and its equivalent `www` hostname, not other subdomains. Start a separate crawl at a relevant subdomain when needed. Empty output means no addresses were found within the crawl's coverage. Partial crawls can exit successfully; inspect `--verbose` when completeness matters. Published addresses are syntax-checked, not verified for deliverability.

## Discover endpoints

```sh
pagelode map endpoints --wait-ms 3000 https://example.com/listings
pagelode map endpoints --har /path/to/capture.har
```

Discovery captures requests during one page load and describes endpoint groups, observed schemas, authentication signals, pagination candidates, and data sources. `--wait-ms` defaults to 1500 and accepts 100–10000 ms. `--stealth` refuses to load unless the browser routes through `PAGELODE_PROXY_URL`. HAR files are limited to 4 MiB. Endpoint replayability is untested; observed schemas and pagination are inferred from samples. `scan`, persistent interactive sessions, and automatic endpoint replay are not installed commands.

## Authenticated profiles

```sh
pagelode profile login account https://example.com/login
pagelode map endpoints --profile account https://example.com/directory
pagelode emails --profile account https://example.com/directory
```

Login opens a visible browser session on the browser service. The user signs in and completes MFA, then presses Enter in the terminal to save and close it. Reuse an existing named profile when requested. Discovery and email finding support profiles; extraction has no `--profile` option.

Named operations use Patchright. Email crawls run serially and skip anonymous sitemap probing. Close the login browser before using its profile, and avoid simultaneous commands selecting the same profile. `emails --render never` cannot use a profile. A missing or expired login needs the login command, not an anonymous substitute.

Profiles are owned by the browser service and default to `pagelode/profiles` under the user config directory (`~/Library/Application Support/pagelode/profiles` on this Mac); `BROWSER_SERVICE_PROFILES_DIR` overrides storage. Treat profile files and HAR captures as private session data. Keep them outside the workspace and never print cookies or storage values.

## HTTP service and details

Use `pagelode serve` when an HTTP interface is needed. Its default address is `http://localhost:8083` (`PORT`), with `GET /healthz` and `POST /extract`, `/map`, `/discover`, and `/emails`. Each POST accepts a JSON `url`; discovery and email requests can select an existing `profile`. `/emails` returns the complete report even though the CLI defaults to plain addresses.

Read only the relevant maintained documentation for detailed options and contracts:

- [Email finding](~/workspace/dev/projects/personal/pagelode/docs/emails.md): rendering, limits, sources, and API request fields.
- [Endpoint discovery](~/workspace/dev/projects/personal/pagelode/docs/discovery.md): HAR input, matching, verbosity, capture limits, and profiles.
- [Configuration](~/workspace/dev/projects/personal/pagelode/docs/configuration.md): environment variables, timeouts, proxies, and browser setup.

For code changes, read the repository's `AGENTS.md` and follow its validation gates. Reinstall the binary to `~/go/bin` after changes.
