import { Client } from "pg";
import { handleAuditRequest, isAuditPath } from "./audits";
import { handleBatchRequest, isBatchPath } from "./batches";
import { ShardLive } from "./live";
import { handleShardRequest, isShardPath } from "./shards";

export { ShardLive };

const sessionCookie = "signals_session";
const sessionMaxAgeSeconds = 60 * 60 * 24 * 30;
const encoder = new TextEncoder();

async function sha256(value: string): Promise<ArrayBuffer> {
  return crypto.subtle.digest("SHA-256", encoder.encode(value));
}

async function sameSecret(given: string, expected: string): Promise<boolean> {
  const [givenHash, expectedHash] = await Promise.all([sha256(given), sha256(expected)]);
  return crypto.subtle.timingSafeEqual(givenHash, expectedHash);
}

async function sessionToken(siteKey: string): Promise<string> {
  const key = await crypto.subtle.importKey("raw", encoder.encode(siteKey), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const signature = await crypto.subtle.sign("HMAC", key, encoder.encode("quickenrich-signals-session"));
  return [...new Uint8Array(signature)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

function readCookie(request: Request, name: string): string | undefined {
  const header = request.headers.get("Cookie") ?? "";
  for (const part of header.split(";")) {
    const [key, ...rest] = part.trim().split("=");
    if (key === name) return rest.join("=");
  }
  return undefined;
}

function loginPage(status: number, message: string): Response {
  const html = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>QuickEnrich</title>
<style>
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #f4f4f5; color: #0b0b0b; font: 15px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; }
  form { width: min(380px, 90vw); padding: 28px; background: #fff; border: 3px solid #0b0b0b; border-radius: 12px; }
  h1 { font-size: 20px; margin: 0 0 4px; }
  p { margin: 0 0 18px; color: #52525b; }
  input { width: 100%; box-sizing: border-box; padding: 10px 12px; font: inherit; border: 2px solid #0b0b0b; border-radius: 8px; }
  button { margin-top: 12px; width: 100%; padding: 10px; font: inherit; font-weight: 800; color: #fff; background: #0b0b0b; border: 0; border-radius: 8px; cursor: pointer; }
  .error { margin: 12px 0 0; color: #b91c1c; font-weight: 700; }
</style>
</head>
<body>
<form method="post" action="/login">
  <h1>QuickEnrich</h1>
  <p>Enter the access key.</p>
  <input type="password" name="key" autocomplete="current-password" autofocus required>
  <button type="submit">Open</button>
  ${message ? `<p class="error">${message}</p>` : ""}
</form>
</body>
</html>`;
  return new Response(html, {
    status,
    headers: { "Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store", "X-Robots-Tag": "noindex" },
  });
}

async function login(request: Request, siteKey: string): Promise<Response> {
  const form = await request.formData();
  const given = form.get("key");
  if (typeof given !== "string" || !(await sameSecret(given, siteKey))) {
    return loginPage(401, "Wrong key.");
  }
  return new Response(null, {
    status: 303,
    headers: {
      Location: "/",
      "Set-Cookie": `${sessionCookie}=${await sessionToken(siteKey)}; Path=/; Max-Age=${sessionMaxAgeSeconds}; HttpOnly; Secure; SameSite=Lax`,
    },
  });
}

function logout(): Response {
  return new Response(null, {
    status: 303,
    headers: { Location: "/", "Set-Cookie": `${sessionCookie}=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax` },
  });
}

async function hasSession(request: Request, siteKey: string): Promise<boolean> {
  const cookie = readCookie(request, sessionCookie);
  return cookie !== undefined && sameSecret(cookie, await sessionToken(siteKey));
}

async function withDatabase(hyperdrive: Hyperdrive, handle: (db: Client) => Promise<Response>): Promise<Response> {
  const db = new Client({ connectionString: hyperdrive.connectionString });
  await db.connect();
  try {
    return await handle(db);
  } finally {
    await db.end();
  }
}

async function signals(db: Client): Promise<Response> {
  const [rows, facts] = await Promise.all([
    db.query("SELECT name, status, method_type, method, description, reason, client_note, next_step FROM signals ORDER BY name COLLATE \"C\""),
    db.query("SELECT name, section, field, value FROM facts ORDER BY id"),
  ]);
  return Response.json({ signals: rows.rows, facts: facts.rows }, { headers: { "Cache-Control": "private, no-store" } });
}

export default {
  async fetch(request, env): Promise<Response> {
    if (!env.SITE_KEY) return new Response("Site key is not configured.", { status: 503 });
    const { pathname } = new URL(request.url);
    if (pathname === "/login" && request.method === "POST") return login(request, env.SITE_KEY);
    if (pathname === "/logout") return logout();
    if (pathname === "/api/shards/ping" && request.method === "POST") {
      const auth = request.headers.get("Authorization") ?? "";
      const token = auth.startsWith("Bearer ") ? auth.slice(7).trim() : "";
      if (!token || !(await sameSecret(token, env.SITE_KEY))) {
        return new Response("Unauthorized", { status: 401 });
      }
      const stub = env.SHARD_LIVE.get(env.SHARD_LIVE.idFromName("global"));
      return stub.fetch(new Request("https://live/ping", { method: "POST", body: request.body, headers: request.headers }));
    }
    if (!(await hasSession(request, env.SITE_KEY))) return loginPage(401, "");
    if (pathname === "/api/shards/live" && request.method === "GET") {
      const url = new URL(request.url);
      const stub = env.SHARD_LIVE.get(env.SHARD_LIVE.idFromName("global"));
      return stub.fetch(new Request(`https://live/state?run=${encodeURIComponent(url.searchParams.get("run") ?? "")}`));
    }
    if (pathname === "/api/signals" && request.method === "GET") return withDatabase(env.HYPERDRIVE, signals);
    if (isAuditPath(pathname)) return withDatabase(env.HYPERDRIVE, (db) => handleAuditRequest(request, db));
    if (isShardPath(pathname)) return handleShardRequest(request, env.DATA_BUCKET);
    if (isBatchPath(pathname)) return handleBatchRequest(request, env, (handle) => withDatabase(env.HYPERDRIVE, handle));
    const response = await env.ASSETS.fetch(request);
    const headers = new Headers(response.headers);
    headers.set("Cache-Control", "private, no-store");
    headers.set("X-Robots-Tag", "noindex");
    return new Response(response.body, { status: response.status, headers });
  },
} satisfies ExportedHandler<Env>;
