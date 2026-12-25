import { useCallback, useEffect, useRef, useState } from "react";

type LiveWorker = {
  run: string;
  worker: string;
  shard: number;
  sites_done: number;
  rate: number;
  crawl_seconds: number;
  updated_at: number;
};

type LiveState = {
  workers: LiveWorker[];
  combined_rate: number;
  in_flight_sites: number;
};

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

type RunOption = {
  run: string;
  heartbeat: Heartbeat | null;
};

type ShardRow = {
  shard: number;
  sites: number;
  pages_crawled: number;
  crawl_seconds: number;
  upload_seconds: number;
  sites_per_second: number;
  live: number;
  blocked: number;
  hard_pool: number;
  uploaded_at: string;
};

type RunDetail = {
  run: string;
  total_shards: number;
  done_shards: number;
  detected_shards?: number;
  heartbeat: Heartbeat | null;
  sites: number;
  pages_crawled: number;
  crawl_seconds: number;
  upload_seconds: number;
  restarts: number;
  render_skipped: number;
  site_timeout: number;
  hard_pool: number;
  local_bytes: number;
  html_bytes: number;
  first_started: string;
  last_uploaded: string;
  status: Record<string, number>;
  dead_reasons: Record<string, number>;
  shards: ShardRow[];
};

function pct(part: number, total: number): string {
  if (total <= 0) return "0.0%";
  return `${((100 * part) / total).toFixed(1)}%`;
}

function ageText(iso: string): string {
  const seconds = Math.max(0, Math.round((Date.now() - Date.parse(iso)) / 1000));
  if (seconds < 60) return `${seconds}s ago`;
  if (seconds < 3600) return `${Math.round(seconds / 60)}m ago`;
  return `${(seconds / 3600).toFixed(1)}h ago`;
}

function durationText(seconds: number): string {
  if (seconds <= 0) return "0s";
  if (seconds < 60) return `${Math.round(seconds)}s`;
  if (seconds < 3600) return `${(seconds / 60).toFixed(1)}m`;
  return `${(seconds / 3600).toFixed(1)}h`;
}

export function ShardsView() {
  const [runs, setRuns] = useState<RunOption[]>([]);
  const [selected, setSelected] = useState("");
  const [detail, setDetail] = useState<RunDetail | null>(null);
  const [live, setLive] = useState<LiveState | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [lastUpdated, setLastUpdated] = useState<number>(0);
  const inFlightByShard = useRef<Map<number, number>>(new Map());

  const loadRuns = useCallback(async () => {
    try {
      const response = await fetch("/api/shards");
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = (await response.json()) as { runs: RunOption[] };
      setRuns(data.runs);
      setSelected((current) => current || data.runs[0]?.run || "");
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, []);

  const loadDetail = useCallback(async (run: string) => {
    if (!run) return;
    try {
      const response = await fetch(`/api/shards/detail?run=${encodeURIComponent(run)}`);
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      setDetail((await response.json()) as RunDetail);
      setLastUpdated(Date.now());
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, []);

  const loadLive = useCallback(async (run: string) => {
    if (!run) return;
    try {
      const response = await fetch(`/api/shards/live?run=${encodeURIComponent(run)}`);
      if (response.ok) {
        setLive((await response.json()) as LiveState);
        setLastUpdated(Date.now());
      }
    } catch {
      return;
    }
  }, []);

  useEffect(() => {
    void loadRuns();
  }, [loadRuns]);

  useEffect(() => {
    if (!selected) return;
    inFlightByShard.current.clear();
    void loadDetail(selected);
    void loadLive(selected);
    const detailTimer = window.setInterval(() => void loadDetail(selected), 10_000);
    const liveTimer = window.setInterval(() => void loadLive(selected), 3_000);
    const liveCount = detail?.status.pages_crawled ?? 0;
  const headerSpeed = crawlComplete && activeWorkers.length > 0 ? live?.combined_rate ?? 0 : wallRate;
  const detectRemainingSites = detail ? Math.max(0, detail.total_shards * 10_000 - detectedTotalSites) : 0;
  const headerEtaSeconds = crawlComplete && detectRemainingSites > 0 && headerSpeed > 0
    ? detectRemainingSites / headerSpeed
    : etaSeconds;

  return () => {
      window.clearInterval(detailTimer);
      window.clearInterval(liveTimer);
    };
  }, [selected, loadDetail, loadLive]);

  const doneSet = new Set(detail?.shards.map((s) => s.shard) ?? []);
  const crawlComplete = detail !== null && detail.total_shards > 0 && detail.done_shards >= detail.total_shards;
  for (const shard of doneSet) {
    inFlightByShard.current.delete(shard);
  }
  const activeWorkers = crawlComplete
    ? (live?.workers ?? [])
    : (live?.workers ?? []).filter((w) => !doneSet.has(w.shard));
  for (const worker of activeWorkers) {
    if (!crawlComplete) {
      const prev = inFlightByShard.current.get(worker.shard) ?? 0;
      if (worker.sites_done > prev) {
        inFlightByShard.current.set(worker.shard, worker.sites_done);
      }
    }
  }
  const hbFresh = detail?.heartbeat ? Date.now() - Date.parse(detail.heartbeat.updated_at) < 180_000 : false;
  const inFlightAlreadyDone = detail?.heartbeat ? doneSet.has(detail.heartbeat.shard) : true;
  let trackedInFlight = 0;
  for (const count of inFlightByShard.current.values()) {
    trackedInFlight += count;
  }
  const inFlightSites =
    trackedInFlight > 0
      ? trackedInFlight
      : hbFresh && !inFlightAlreadyDone
        ? (detail?.heartbeat?.sites_done ?? 0)
        : 0;
  const totalSitesDone = (detail?.sites ?? 0) + inFlightSites;
  const totalShardsProgress = detail
    ? Math.min(detail.total_shards, detail.done_shards + inFlightSites / 10_000)
    : 0;
  const progress = detail && detail.total_shards > 0 ? Math.min(100, (100 * totalShardsProgress) / detail.total_shards) : 0;
  const byTime = detail ? [...detail.shards].sort((a, b) => b.uploaded_at.localeCompare(a.uploaded_at)) : [];
  const recent = byTime.slice(0, 5);
  let wallRate = 0;
  if (activeWorkers.length > 0 && (live?.combined_rate ?? 0) > 0) {
    wallRate = live?.combined_rate ?? 0;
  } else if (recent.length >= 2) {
    const newest = Date.parse(recent[0].uploaded_at);
    const oldest = Date.parse(recent[recent.length - 1].uploaded_at);
    const spanSeconds = (newest - oldest) / 1000;
    const recentSites = recent.slice(0, -1).reduce((sum, row) => sum + row.sites, 0);
    if (spanSeconds > 0 && recentSites > 0) wallRate = recentSites / spanSeconds;
  } else if (recent.length === 1 && recent[0].crawl_seconds > 0) {
    wallRate = recent[0].sites / recent[0].crawl_seconds;
  }
  const remainingSites = detail ? Math.max(0, detail.total_shards * 10_000 - totalSitesDone) : 0;
  const etaSeconds = wallRate > 0 ? remainingSites / wallRate : 0;
  const detectInFlightSites = crawlComplete
    ? activeWorkers.reduce((sum, w) => sum + w.sites_done, 0)
    : 0;
  const detectedTotalSites = (detail?.detected_shards ?? 0) * 10_000 + detectInFlightSites;
  const detectedPct =
    detail && detail.total_shards > 0
      ? Math.min(100, (100 * detectedTotalSites) / (detail.total_shards * 10_000))
      : 0;

  const liveCount = detail?.status.pages_crawled ?? 0;
  const headerSpeed = crawlComplete && activeWorkers.length > 0 ? live?.combined_rate ?? 0 : wallRate;
  const detectRemainingSites = detail ? Math.max(0, detail.total_shards * 10_000 - detectedTotalSites) : 0;
  const headerEtaSeconds = crawlComplete && detectRemainingSites > 0 && headerSpeed > 0
    ? detectRemainingSites / headerSpeed
    : etaSeconds;

  return (
    <div style={{ padding: "16px 24px", maxWidth: 1120 }}>
      <header className="bar" style={{ marginBottom: 16 }}>
        <select value={selected} onChange={(e) => setSelected(e.target.value)}>
          {runs.map((item) => (
            <option key={item.run} value={item.run}>
              {item.run}
            </option>
          ))}
        </select>
        {detail?.heartbeat && (
          <span style={{ fontWeight: 600, color: hbFresh ? "#15803d" : "#b45309" }}>
            {hbFresh ? "Live" : "Stale"} · shard {detail.heartbeat.shard}
            {inFlightSites > 0 ? ` (${inFlightSites.toLocaleString()} / 10,000)` : ""} ·{" "}
            {durationText(detail.heartbeat.crawl_seconds)} in · {ageText(detail.heartbeat.updated_at)}
          </span>
        )}
        <button type="button" className="push" onClick={() => void loadDetail(selected)}>
          Reload{lastUpdated > 0 ? ` · ${new Date(lastUpdated).toLocaleTimeString()}` : ""}
        </button>
      </header>

      {error && <div className="empty">Error: {error}</div>}
      {!detail && !error && <div className="empty">Loading shards...</div>}

      {detail && (
        <>
          <div style={{ marginBottom: 18 }}>
            <div style={{ display: "flex", justifyContent: "space-between", marginBottom: 6, fontWeight: 600 }}>
              <span>
                {detail.done_shards} / {detail.total_shards} shards ({progress.toFixed(1)}%)
              </span>
              <span>
                {totalSitesDone.toLocaleString()} sites · {detail.pages_crawled.toLocaleString()} pages
              </span>
            </div>
            <div style={{ height: 12, background: "#e4e4e7", borderRadius: 6, overflow: "hidden" }}>
              <div style={{ width: `${progress}%`, height: "100%", background: "#1d63b8", transition: "width 0.3s" }} />
            </div>
            {detail.done_shards > 0 && (
              <div style={{ marginTop: 10 }}>
                <div style={{ display: "flex", justifyContent: "space-between", marginBottom: 4, fontSize: 13, fontWeight: 600, color: "#15803d" }}>
                  <span>
                    Attributes detected: {detail.detected_shards ?? 0} / {detail.total_shards} shards (
                    {detectedPct.toFixed(1)}%)
                  </span>
                  <span>{detectedTotalSites.toLocaleString()} sites enriched</span>
                </div>
                <div style={{ height: 10, background: "#e4e4e7", borderRadius: 6, overflow: "hidden" }}>
                  <div
                    style={{
                      width: `${detectedPct}%`,
                      height: "100%",
                      background: "#16a34a",
                      transition: "width 0.3s",
                    }}
                  />
                </div>
              </div>
            )}
          </div>

          <div
            style={{
              display: "grid",
              gridTemplateColumns: "repeat(auto-fit, minmax(170px, 1fr))",
              gap: 12,
              marginBottom: 22,
            }}
          >
            <div style={{ padding: 12, border: "1px solid #d4d4d8", borderRadius: 8 }}>
              <div style={{ fontSize: 12, color: "#71717a" }}>Combined speed</div>
              <div style={{ fontSize: 22, fontWeight: 700 }}>{headerSpeed.toFixed(1)} /s</div>
            </div>
            <div style={{ padding: 12, border: "1px solid #d4d4d8", borderRadius: 8 }}>
              <div style={{ fontSize: 12, color: "#71717a" }}>ETA remaining</div>
              <div style={{ fontSize: 22, fontWeight: 700 }}>
                {crawlComplete && detectRemainingSites === 0
                  ? "Done"
                  : headerEtaSeconds > 0
                    ? durationText(headerEtaSeconds)
                    : remainingSites === 0
                      ? "Done"
                      : "Waiting for shard 1"}
              </div>
            </div>
            <div style={{ padding: 12, border: "1px solid #d4d4d8", borderRadius: 8 }}>
              <div style={{ fontSize: 12, color: "#71717a" }}>Live sites</div>
              <div style={{ fontSize: 22, fontWeight: 700 }}>{pct(liveCount, detail.sites)}</div>
            </div>
            <div style={{ padding: 12, border: "1px solid #d4d4d8", borderRadius: 8 }}>
              <div style={{ fontSize: 12, color: "#71717a" }}>Hard pool (Pass 2)</div>
              <div style={{ fontSize: 22, fontWeight: 700 }}>
                {detail.hard_pool.toLocaleString()} ({pct(detail.hard_pool, detail.sites)})
              </div>
            </div>
            <div style={{ padding: 12, border: "1px solid #d4d4d8", borderRadius: 8 }}>
              <div style={{ fontSize: 12, color: "#71717a" }}>Restarts</div>
              <div style={{ fontSize: 22, fontWeight: 700 }}>{detail.restarts}</div>
            </div>
          </div>

          {activeWorkers.length > 0 && (
            <div style={{ marginBottom: 22 }}>
              <h3 style={{ margin: "0 0 8px" }}>Live workers ({activeWorkers.length} active · updates every 5s)</h3>
              <table className="table">
                <thead>
                  <tr>
                    <th>Worker</th>
                    <th>Shard</th>
                    <th>Progress</th>
                    <th>Live speed</th>
                    <th>Last ping</th>
                  </tr>
                </thead>
                <tbody>
                  {activeWorkers.map((worker) => (
                    <tr key={worker.worker}>
                      <td>{worker.worker}</td>
                      <td>#{worker.shard}</td>
                      <td>
                        {worker.sites_done.toLocaleString()} / 10,000 ({pct(worker.sites_done, 10_000)})
                      </td>
                      <td>{worker.rate.toFixed(1)}/s</td>
                      <td>{Math.max(0, Math.round((Date.now() - worker.updated_at) / 1000))}s ago</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {detail.sites > 0 && (
            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 20, marginBottom: 24 }}>
              <div>
                <h3 style={{ margin: "0 0 8px" }}>Site status</h3>
                <table className="table">
                  <thead>
                    <tr>
                      <th>Status</th>
                      <th>Sites</th>
                      <th>%</th>
                    </tr>
                  </thead>
                  <tbody>
                    {Object.entries(detail.status)
                      .sort((a, b) => b[1] - a[1])
                      .map(([name, count]) => (
                        <tr key={name}>
                          <td>{name}</td>
                          <td>{count.toLocaleString()}</td>
                          <td>{pct(count, detail.sites)}</td>
                        </tr>
                      ))}
                    <tr>
                      <td>render_skipped (flag)</td>
                      <td>{detail.render_skipped.toLocaleString()}</td>
                      <td>{pct(detail.render_skipped, detail.sites)}</td>
                    </tr>
                    <tr>
                      <td>site_timeout (flag)</td>
                      <td>{detail.site_timeout.toLocaleString()}</td>
                      <td>{pct(detail.site_timeout, detail.sites)}</td>
                    </tr>
                  </tbody>
                </table>
              </div>

              <div>
                <h3 style={{ margin: "0 0 8px" }}>Completed shards (newest first)</h3>
                <table className="table">
                  <thead>
                    <tr>
                      <th>Shard</th>
                      <th>Speed</th>
                      <th>Upload</th>
                      <th>Live</th>
                      <th>Hard pool</th>
                    </tr>
                  </thead>
                  <tbody>
                    {byTime.slice(0, 25).map((row) => (
                      <tr key={row.shard}>
                          <td>#{row.shard}</td>
                          <td>{row.sites_per_second.toFixed(1)}/s</td>
                          <td>{durationText(row.upload_seconds)}</td>
                          <td>{pct(row.live, row.sites)}</td>
                          <td>{row.hard_pool.toLocaleString()}</td>
                        </tr>
                      ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}
