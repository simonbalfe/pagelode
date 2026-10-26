#!/bin/sh
set -eu

fixture_port="${PAGELODE_SMOKE_FIXTURE_PORT:-38084}"
api_port="${PAGELODE_SMOKE_API_PORT:-38083}"
browser_port="${PAGELODE_SMOKE_BROWSER_PORT:-38090}"
browser_token="smoke-browser-token"
work_dir="$(mktemp -d)"
api_pid=""
browser_pid=""
fixture_pid=""
postgres_container=""

cleanup() {
	for pid in "$api_pid" "$browser_pid" "$fixture_pid"; do
    if [ -n "$pid" ]; then
      kill "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
    fi
  done
  if [ -n "$postgres_container" ]; then
    docker rm -f "$postgres_container" >/dev/null 2>&1 || true
  fi
  rm -rf "$work_dir"
}

trap cleanup EXIT INT TERM

printf '%s\n' '<!doctype html><html><head><title>PageLode fixture</title></head><body><main><h1>PageLode fixture</h1><p>This local document verifies that retrieval, classification, extraction, and provider routing all cross the expected service boundaries successfully.</p></main></body></html>' > "$work_dir/index.html"
printf '%s\n' '<!doctype html><html><head><title>PageLode shell</title></head><body><div id="app"></div><script>const app = document.querySelector("#app"); const heading = document.createElement("h1"); heading.textContent = "Rendered by the browser service"; app.appendChild(heading); const copy = document.createElement("p"); copy.textContent = "This content only exists after JavaScript executes, proving that PageLode escalated an application shell into the browser service."; app.appendChild(copy);</script></body></html>' > "$work_dir/shell.html"
: > "$work_dir/lazy-1.js"
: > "$work_dir/lazy-2.js"
: > "$work_dir/lazy-3.js"
printf '%s\n' '<!doctype html><html><head><title>PageLode lazy</title></head><body><h1>Lazy loading fixture</h1><section class="lazy" data-n="1" style="min-height:900px"></section><section class="lazy" data-n="2" style="min-height:900px"></section><section class="lazy" data-n="3" style="min-height:900px"></section><section class="lazy" data-n="4" style="min-height:900px"></section><script src="lazy-1.js"></script><script src="lazy-2.js"></script><script src="lazy-3.js"></script><script>const observer = new IntersectionObserver((entries) => { for (const entry of entries) { if (!entry.isIntersecting || entry.target.dataset.done) continue; entry.target.dataset.done = "1"; const n = entry.target.dataset.n; entry.target.innerHTML = "<h2>Section " + n + " heading</h2><p>Lazy section " + n + " arrived after scrolling into view.</p>"; } }); document.querySelectorAll(".lazy").forEach((section) => observer.observe(section));</script></body></html>' > "$work_dir/lazy.html"
printf '%s\n' '{"items":[{"id":1,"price":125000}],"nextCursor":"smoke-secret"}' > "$work_dir/data.json"
printf '%s\n' '<html><head><title>Discovery fixture</title></head><body><h1>Listings</h1><script>fetch("/data.json?token=smoke-secret", {headers:{Authorization:"Bearer smoke-secret"}});</script></body></html>' > "$work_dir/discover.html"
python3 -m http.server "$fixture_port" --bind 127.0.0.1 --directory "$work_dir" >"$work_dir/fixture.log" 2>&1 &
fixture_pid="$!"

wait_healthy() {
  attempt=0
  until curl -fsS "$1/healthz" >/dev/null 2>&1; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 80 ]; then
      sed -n '1,200p' "$2"
      exit 1
    fi
    sleep 0.25
  done
}

BROWSER_SERVICE_PORT="$browser_port" BROWSER_SERVICE_TOKEN="$browser_token" BROWSER_SERVICE_HEADLESS=true BROWSER_SERVICE_CHANNEL= BROWSER_SERVICE_DATA_DIR="$work_dir/identities" BROWSER_SERVICE_PROFILES_DIR="$work_dir/profiles" BROWSER_SERVICE_LIGHTPANDA_PATH="${BROWSER_SERVICE_LIGHTPANDA_PATH:-$PWD/bin/lightpanda}" node browser-service/src/server.ts >"$work_dir/browser.log" 2>&1 &
browser_pid="$!"
wait_healthy "http://127.0.0.1:$browser_port" "$work_dir/browser.log"

if [ -z "${PAGELODE_DATABASE_URL:-}" ]; then
  postgres_port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
  postgres_container="pagelode-smoke-pg-$$"
  docker run -d --rm --name "$postgres_container" -e POSTGRES_PASSWORD=smoke -p "127.0.0.1:$postgres_port:5432" postgres:17 >/dev/null
  attempt=0
  until docker exec "$postgres_container" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 120 ]; then
      docker logs "$postgres_container"
      exit 1
    fi
    sleep 0.25
  done
  PAGELODE_DATABASE_URL="postgres://postgres:smoke@127.0.0.1:$postgres_port/postgres?sslmode=disable"
fi

go build -o "$work_dir/pagelode" ./cmd/pagelode
export PAGELODE_BROWSER_URL="http://127.0.0.1:$browser_port" PAGELODE_BROWSER_TOKEN="$browser_token" PAGELODE_PROTECTED_DOMAINS="localhost" PAGELODE_DATABASE_URL
sed 's/Rendered by the browser service/Rendered by Lightpanda/' "$work_dir/shell.html" > "$work_dir/lightpanda.html"
"$work_dir/pagelode" --json "http://127.0.0.1:$fixture_port/lightpanda.html" > "$work_dir/lightpanda.json"
grep -q '"provider": "lightpanda"' "$work_dir/lightpanda.json"
grep -q 'Rendered by Lightpanda' "$work_dir/lightpanda.json"
PORT="$api_port" PAGELODE_LIGHTPANDA_TIMEOUT_MS=0 "$work_dir/pagelode" serve >"$work_dir/api.log" 2>&1 &
api_pid="$!"
wait_healthy "http://127.0.0.1:$api_port" "$work_dir/api.log"

tls_result="$(curl -fsS "http://127.0.0.1:$api_port/extract" -H 'content-type: application/json' -d "{\"url\":\"http://127.0.0.1:$fixture_port/index.html\"}")"
shell_result="$(curl -fsS "http://127.0.0.1:$api_port/extract" -H 'content-type: application/json' -d "{\"url\":\"http://127.0.0.1:$fixture_port/shell.html\"}")"
patchright_result="$(curl -fsS "http://127.0.0.1:$api_port/extract" -H 'content-type: application/json' -d "{\"url\":\"http://localhost:$fixture_port/index.html\"}")"

printf '%s' "$tls_result" | grep -q '"provider":"tls"'
printf '%s' "$tls_result" | grep -q '"outcome":"ok"'
printf '%s' "$shell_result" | grep -q '"provider":"patchright"'
printf '%s' "$shell_result" | grep -q '"outcome":"ok"'
printf '%s' "$shell_result" | grep -q 'Rendered by the browser service'
printf '%s' "$patchright_result" | grep -q '"provider":"patchright"'
printf '%s' "$patchright_result" | grep -q '"outcome":"ok"'

lazy_plain="$(curl -fsS "http://127.0.0.1:$api_port/extract" -H 'content-type: application/json' -d "{\"url\":\"http://127.0.0.1:$fixture_port/lazy.html\"}")"
lazy_scrolled="$(curl -fsS "http://127.0.0.1:$api_port/extract" -H 'content-type: application/json' -d "{\"url\":\"http://127.0.0.1:$fixture_port/lazy.html\",\"scroll\":10}")"
printf '%s' "$lazy_plain" | grep -q 'Section 1 heading'
if printf '%s' "$lazy_plain" | grep -q 'Section 4 heading'; then
  echo 'lazy sections loaded without scrolling' >&2
  exit 1
fi
printf '%s' "$lazy_scrolled" | grep -q 'Section 4 heading'
"$work_dir/pagelode" --json "http://127.0.0.1:$fixture_port/shell.html" > "$work_dir/remembered.json"
grep -q '"provider": "patchright"' "$work_dir/remembered.json"
if grep -q '"provider": "tls"' "$work_dir/remembered.json"; then
  echo 'a second process did not reuse the persisted browser route' >&2
  exit 1
fi
for fixture_host in 127.0.0.1 localhost; do
  discovery_result="$(curl -fsS "http://127.0.0.1:$api_port/discover" -H 'content-type: application/json' -d "{\"url\":\"http://$fixture_host:$fixture_port/discover.html\",\"waitMs\":200}")"
  printf '%s' "$discovery_result" | grep -q '"path":"/data.json"'
  printf '%s' "$discovery_result" | grep -q '"kind":"bearer"'
  printf '%s' "$discovery_result" | grep -q '"path":"$.items\[\].price"'
  if printf '%s' "$discovery_result" | grep -q 'smoke-secret'; then
    exit 1
  fi
done
printf '%s\n' '<html><body><main><h1>Contact directory</h1></main><footer><a href="mailto:footer@example.org">Contact</a></footer></body></html>' > "$work_dir/emails.html"
printf '%s\n' '{"people":[{"email":"dynamic@example.org"}],"token":"smoke-secret"}' > "$work_dir/emails.json"
printf '%s\n' '<html><body><h1>Team</h1><script>fetch("/emails.json?token=smoke-secret").then(r=>r.json()).then(data=>{document.body.append(data.people[0].email)})</script></body></html>' > "$work_dir/email-shell.html"
for fixture_host in 127.0.0.1 localhost; do
  email_result="$(curl -fsS "http://127.0.0.1:$api_port/emails" -H 'content-type: application/json' -d "{\"url\":\"http://$fixture_host:$fixture_port/email-shell.html\",\"maxPages\":1}")"
  printf '%s' "$email_result" | grep -q 'dynamic@example.org'
  printf '%s' "$email_result" | grep -q 'network_json'
  if printf '%s' "$email_result" | grep -q 'smoke-secret'; then
    exit 1
  fi
done
"$work_dir/pagelode" emails --max-pages 1 --render never "http://127.0.0.1:$fixture_port/emails.html" > "$work_dir/emails-cli.txt"
grep -qx 'footer@example.org' "$work_dir/emails-cli.txt"
email_site="http://127.0.0.1:$fixture_port/emails.html?run=$$-$(date +%s)"
printf '%s\n' "$email_site" | "$work_dir/pagelode" emails --input - --max-pages 1 --workers 1 > "$work_dir/emails-input.txt" 2>/dev/null
grep -q '^1 sites crawled, 1 with emails' "$work_dir/emails-input.txt"
printf '%s\n' "$email_site" | "$work_dir/pagelode" emails --input - --max-pages 1 --workers 1 2> "$work_dir/emails-resume.txt" >/dev/null
grep -q '1 sites, 1 already done, 0 to crawl' "$work_dir/emails-resume.txt"
"$work_dir/pagelode" map endpoints --wait-ms 100 "http://127.0.0.1:$fixture_port/discover.html" > "$work_dir/discovery-cli.json"
grep -q '"path": "/data.json"' "$work_dir/discovery-cli.json"
printf '%s\n' 'PageLode smoke test passed: extraction through Lightpanda and Chrome, persisted routes, discovery, and email finding through the browser service'
