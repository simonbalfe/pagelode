import { DurableObject } from "cloudflare:workers";

export type LiveWorker = {
  run: string;
  worker: string;
  shard: number;
  sites_done: number;
  rate: number;
  crawl_seconds: number;
  updated_at: number;
};

const staleWindowMs = 120_000;

export class ShardLive extends DurableObject {
  private workers = new Map<string, LiveWorker>();

  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    const now = Date.now();
    this.prune(now);

    if (request.method === "POST" && url.pathname === "/ping") {
      const payload = (await request.json()) as Partial<LiveWorker>;
      if (!payload.run || !payload.worker || !payload.shard) {
        return Response.json({ error: "missing run, worker, or shard" }, { status: 400 });
      }
      const key = `${payload.run}:${payload.worker}`;
      this.workers.set(key, {
        run: payload.run,
        worker: payload.worker,
        shard: payload.shard,
        sites_done: payload.sites_done ?? 0,
        rate: payload.rate ?? 0,
        crawl_seconds: payload.crawl_seconds ?? 0,
        updated_at: now,
      });
      return Response.json({ ok: true });
    }

    if (request.method === "GET" && url.pathname === "/state") {
      const run = url.searchParams.get("run") ?? "";
      const active = [...this.workers.values()]
        .filter((item) => !run || item.run === run)
        .sort((a, b) => a.shard - b.shard);
      const combinedRate = active.reduce((sum, item) => sum + item.rate, 0);
      const inFlightSites = active.reduce((sum, item) => sum + item.sites_done, 0);
      return Response.json(
        { workers: active, combined_rate: combinedRate, in_flight_sites: inFlightSites },
        { headers: { "Cache-Control": "private, no-store" } },
      );
    }

    return new Response("Not found", { status: 404 });
  }

  private prune(now: number) {
    for (const [key, item] of this.workers) {
      if (now - item.updated_at > staleWindowMs) {
        this.workers.delete(key);
      }
    }
  }
}
