type Heartbeat = {
  run: string;
  shard: number;
  pending: number;
  total: number;
  sites_done?: number;
  restarts: number;
  crawl_seconds: number;
  updated_at: string;
};

type ShardMarker = {
  run: string;
  shard: number;
  started_at: string;
  crawled_at: string;
  uploaded_at: string;
  crawl_seconds: number;
  upload_seconds: number;
  sites_per_second: number;
  restarts: number;
  sites: number;
  pages_crawled: number;
  status: Record<string, number>;
  dead_reasons: Record<string, number>;
  render_skipped: number;
  site_timeout: number;
  hard_pool?: number;
  local_bytes: number;
  html_bytes: number;
};

type RunSummaryItem = {
  run: string;
  heartbeat: Heartbeat | null;
};

export function isShardPath(pathname: string): boolean {
  return pathname === "/api/shards" || pathname === "/api/shards/detail";
}

async function listAllKeys(bucket: R2Bucket, prefix: string): Promise<string[]> {
  const keys: string[] = [];
  let cursor: string | undefined;
  for (;;) {
    const page = await bucket.list(cursor ? { prefix, cursor, limit: 1000 } : { prefix, limit: 1000 });
    for (const object of page.objects) keys.push(object.key);
    if (!page.truncated) break;
    cursor = page.cursor;
  }
  return keys;
}

async function readJSON<T>(bucket: R2Bucket, key: string): Promise<T | null> {
  const object = await bucket.get(key);
  if (!object) return null;
  try {
    return (await object.json()) as T;
  } catch {
    return null;
  }
}

async function listRuns(bucket: R2Bucket): Promise<Response> {
  const roots = ["runs/", "bench/"];
  const prefixes: string[] = [];
  for (const root of roots) {
    const listed = await bucket.list({ prefix: root, delimiter: "/" });
    for (const prefix of listed.delimitedPrefixes) {
      prefixes.push(prefix.replace(/\/$/, ""));
    }
  }
  prefixes.sort((a, b) => {
    const aIsRun = a.startsWith("runs/") ? 0 : 1;
    const bIsRun = b.startsWith("runs/") ? 0 : 1;
    if (aIsRun !== bIsRun) return aIsRun - bIsRun;
    return b.localeCompare(a);
  });
  const items: RunSummaryItem[] = await Promise.all(
    prefixes.map(async (run) => ({
      run,
      heartbeat: await readJSON<Heartbeat>(bucket, `${run}/_heartbeat.json`),
    })),
  );
  return Response.json({ runs: items }, { headers: { "Cache-Control": "private, no-store" } });
}

async function runDetail(bucket: R2Bucket, run: string): Promise<Response> {
  if (!run || (!run.startsWith("runs/") && !run.startsWith("bench/"))) {
    return Response.json({ error: "Invalid run prefix" }, { status: 400 });
  }
  const [shardKeys, outKeys, heartbeat] = await Promise.all([
    listAllKeys(bucket, `${run}/shards/`),
    listAllKeys(bucket, `${run}/out/`),
    readJSON<Heartbeat>(bucket, `${run}/_heartbeat.json`),
  ]);
  const totalShards = shardKeys.filter((key) => /\/shard-\d+\.csv$/.test(key)).length;
  const doneKeys = outKeys.filter((key) => key.endsWith("/_done.json")).sort();
  const detectedShards = outKeys.filter((key) => key.endsWith("/_detect_done.json")).length;
  const markers = (await Promise.all(doneKeys.map((key) => readJSON<ShardMarker>(bucket, key)))).filter(
    (item): item is ShardMarker => item !== null,
  );
  markers.sort((a, b) => a.shard - b.shard);

  let sites = 0;
  let pagesCrawled = 0;
  let crawlSeconds = 0;
  let uploadSeconds = 0;
  let restarts = 0;
  let renderSkipped = 0;
  let siteTimeout = 0;
  let hardPool = 0;
  let localBytes = 0;
  let htmlBytes = 0;
  let firstStarted = "";
  let lastUploaded = "";
  const status: Record<string, number> = {};
  const deadReasons: Record<string, number> = {};

  for (const marker of markers) {
    sites += marker.sites;
    pagesCrawled += marker.pages_crawled;
    crawlSeconds += marker.crawl_seconds;
    uploadSeconds += marker.upload_seconds;
    restarts += marker.restarts;
    renderSkipped += marker.render_skipped;
    siteTimeout += marker.site_timeout;
    hardPool += marker.hard_pool ?? 0;
    localBytes += marker.local_bytes;
    htmlBytes += marker.html_bytes;
    if (!firstStarted || marker.started_at < firstStarted) firstStarted = marker.started_at;
    if (!lastUploaded || marker.uploaded_at > lastUploaded) lastUploaded = marker.uploaded_at;
    for (const [key, value] of Object.entries(marker.status ?? {})) {
      status[key] = (status[key] ?? 0) + value;
    }
    for (const [key, value] of Object.entries(marker.dead_reasons ?? {})) {
      deadReasons[key] = (deadReasons[key] ?? 0) + value;
    }
  }

  return Response.json(
    {
      run,
      total_shards: totalShards,
      done_shards: markers.length,
      detected_shards: detectedShards,
      heartbeat,
      sites,
      pages_crawled: pagesCrawled,
      crawl_seconds: crawlSeconds,
      upload_seconds: uploadSeconds,
      restarts,
      render_skipped: renderSkipped,
      site_timeout: siteTimeout,
      hard_pool: hardPool,
      local_bytes: localBytes,
      html_bytes: htmlBytes,
      first_started: firstStarted,
      last_uploaded: lastUploaded,
      status,
      dead_reasons: deadReasons,
      shards: markers.map((marker) => ({
        shard: marker.shard,
        sites: marker.sites,
        pages_crawled: marker.pages_crawled,
        crawl_seconds: marker.crawl_seconds,
        upload_seconds: marker.upload_seconds,
        sites_per_second: marker.sites_per_second,
        live: marker.status?.pages_crawled ?? 0,
        blocked: marker.status?.blocked ?? 0,
        hard_pool: marker.hard_pool ?? 0,
        uploaded_at: marker.uploaded_at,
      })),
    },
    { headers: { "Cache-Control": "private, no-store" } },
  );
}

export async function handleShardRequest(request: Request, bucket: R2Bucket): Promise<Response> {
  if (request.method !== "GET") return new Response("Method not allowed", { status: 405 });
  const url = new URL(request.url);
  if (url.pathname === "/api/shards") return listRuns(bucket);
  if (url.pathname === "/api/shards/detail") return runDetail(bucket, url.searchParams.get("run") ?? "");
  return new Response("Not found", { status: 404 });
}
