import type { Client } from "pg";

type WithDatabase = (handle: (db: Client) => Promise<Response>) => Promise<Response>;

const noStore = { "Cache-Control": "private, no-store" };
const batchPath = /^\/v1\/batches\/([\w.-]+)(\/data|\/sites\/([^/]+)(\/links)?|\/pages\/[^/]+\/markdown)?$/;
const siteSummaryFields = [
  "company_id", "website", "crawl_status", "last_error", "is_live", "http_status", "final_url", "redirect_type",
  "is_parked_domain", "parked_vendor", "has_js_rendering", "has_antibot_software", "antibot_vendor", "has_cloudflare",
  "pages_found", "pages_crawled", "site_language", "site_timeout", "llm_cost_usd",
];

type SavedBatch = {
  batch_id: string;
  status: string;
  sites: number;
  llm: number;
  created_at: string | null;
  started_at: string | null;
  finished_at: string | null;
  page_type_counts: string | null;
};

export function isBatchPath(pathname: string): boolean {
  return pathname === "/v1/batches" || pathname.startsWith("/v1/batches/");
}

export async function handleBatchRequest(request: Request, env: Env, withDatabase: WithDatabase): Promise<Response> {
  if (request.method !== "GET") return Response.json({ error: "Only GET is allowed." }, { status: 405 });
  const { pathname } = new URL(request.url);
  if (pathname === "/v1/batches") return listBatches(request, env, withDatabase);
  const upstream = await callLive(request, env);
  if (upstream.status !== 404 && upstream.status !== 502) return upstream;
  const match = pathname.match(batchPath);
  if (!match?.[1]) return upstream;
  const [, batchId, rest, companyId, links] = match as [string, string, string | undefined, string | undefined, string | undefined];
  return withDatabase(async (db) => {
    const batch = await savedBatch(db, batchId);
    if (!batch) return upstream;
    if (!rest) return Response.json(progress(batch), { headers: noStore });
    if (rest === "/data") return Response.json(await batchData(db, batch), { headers: noStore });
    if (companyId && links) return Response.json({ links: [] }, { headers: noStore });
    if (companyId) return siteDetail(db, batchId, decodeURIComponent(companyId));
    return new Response("Page markdown is not kept for saved batches.", { status: 404, headers: noStore });
  });
}

async function callLive(request: Request, env: Env): Promise<Response> {
  const { pathname, search } = new URL(request.url);
  let upstream: Response;
  try {
    upstream = await fetch(new URL(pathname + search, env.QE_API_URL), { headers: { Authorization: `Bearer ${env.QE_API_KEY}` } });
  } catch {
    return Response.json({ error: "Batch API is unreachable." }, { status: 502 });
  }
  if (upstream.status === 401) return Response.json({ error: "Batch API rejected the Worker key." }, { status: 502 });
  const headers = new Headers(noStore);
  const contentType = upstream.headers.get("Content-Type");
  if (contentType) headers.set("Content-Type", contentType);
  return new Response(upstream.body, { status: upstream.status, headers });
}

async function listBatches(request: Request, env: Env, withDatabase: WithDatabase): Promise<Response> {
  const upstream = await callLive(request, env);
  const live: { batches: { id: string }[] } = upstream.ok ? await upstream.json() : { batches: [] };
  return withDatabase(async (db) => {
    const saved = await db.query<SavedBatch>("SELECT batch_id, status, sites, llm, created_at, started_at, finished_at, page_type_counts FROM batches ORDER BY created_at DESC");
    const savedIds = new Set(saved.rows.map((row) => row.batch_id));
    const liveIds = new Set(live.batches.map((batch) => batch.id));
    const batches = [
      ...live.batches.map((batch) => ({ ...batch, saved: savedIds.has(batch.id) })),
      ...saved.rows.filter((row) => !liveIds.has(row.batch_id)).map(progress),
    ];
    return Response.json({ batches }, { headers: noStore });
  });
}

async function savedBatch(db: Client, batchId: string): Promise<SavedBatch | undefined> {
  const result = await db.query<SavedBatch>(
    "SELECT batch_id, status, sites, llm, created_at, started_at, finished_at, page_type_counts FROM batches WHERE batch_id = $1",
    [batchId],
  );
  return result.rows[0];
}

function progress(batch: SavedBatch) {
  return {
    id: batch.batch_id,
    status: batch.status,
    sites: batch.sites,
    llm: batch.llm === 1,
    created_at: batch.created_at ?? "",
    started_at: batch.started_at ?? undefined,
    finished_at: batch.finished_at ?? undefined,
    crawled: batch.sites,
    detected: batch.sites,
    saved: true,
  };
}

async function batchData(db: Client, batch: SavedBatch) {
  const [sites, attributes] = await Promise.all([
    db.query<{ data: string }>("SELECT data FROM sites WHERE batch_id = $1 ORDER BY company_id COLLATE \"C\"", [batch.batch_id]),
    db.query<{ company_id: string; detector_version: string | null; row: Record<string, unknown> }>(
      "SELECT company_id, max(detector_version) AS detector_version, jsonb_object_agg(signal, value::jsonb) AS row FROM signal_values WHERE batch_id = $1 GROUP BY company_id ORDER BY company_id COLLATE \"C\"",
      [batch.batch_id],
    ),
  ]);
  return {
    batch: progress(batch),
    sites: sites.rows.map((row) => summary(JSON.parse(row.data))),
    attributes: attributes.rows.map((row) => ({ company_id: row.company_id, detector_version: row.detector_version, ...row.row })),
    page_type_counts: batch.page_type_counts ? JSON.parse(batch.page_type_counts) : {},
  };
}

function summary(site: Record<string, unknown>): Record<string, unknown> {
  return Object.fromEntries(siteSummaryFields.filter((field) => field in site).map((field) => [field, site[field]]));
}

async function siteDetail(db: Client, batchId: string, companyId: string): Promise<Response> {
  const [site, evidence] = await Promise.all([
    db.query<{ data: string }>("SELECT data FROM sites WHERE batch_id = $1 AND company_id = $2", [batchId, companyId]),
    db.query<{ signal: string; confidence: string | null; method: string | null; null_reason: string | null; evidence: string | null; detector_version: string | null }>(
      "SELECT signal, confidence, method, null_reason, evidence, detector_version FROM signal_values WHERE batch_id = $1 AND company_id = $2 AND (confidence IS NOT NULL OR null_reason IS NOT NULL) ORDER BY signal COLLATE \"C\"",
      [batchId, companyId],
    ),
  ]);
  if (!site.rows[0]) return Response.json({ error: "No such site in this batch." }, { status: 404, headers: noStore });
  return Response.json(
    {
      site: JSON.parse(site.rows[0].data),
      pages: [],
      evidence: evidence.rows.map((row) => ({
        company_id: companyId,
        attribute: row.signal,
        confidence: row.confidence ?? "",
        method: row.method ?? "",
        evidence: row.evidence ? JSON.parse(row.evidence) : [],
        null_reason: row.null_reason ?? undefined,
        detector_version: row.detector_version ?? "",
      })),
    },
    { headers: noStore },
  );
}
