import type { BatchProgress as Progress } from "./types";

function duration(minutes: number): string {
  if (!Number.isFinite(minutes)) return "";
  const hours = Math.floor(minutes / 60);
  const rest = Math.round(minutes % 60);
  return hours > 0 ? `${hours}h ${rest}m` : `${rest}m`;
}

function pace(progress: Progress): string {
  if (!progress.started_at || progress.crawled === 0) return "";
  const end = progress.finished_at ? Date.parse(progress.finished_at) : Date.now();
  const minutes = (end - Date.parse(progress.started_at)) / 60_000;
  const perMinute = progress.crawled / minutes;
  const parts = [`${perMinute.toFixed(1)} sites/min`, `${duration(minutes)} elapsed`];
  if (progress.status === "running" && progress.crawled < progress.sites) {
    parts.push(`about ${duration((progress.sites - progress.crawled) / perMinute)} left`);
  }
  return parts.join(", ");
}

export function BatchProgress({ progress }: { progress: Progress }) {
  const share = progress.sites ? Math.min(100, (progress.crawled / progress.sites) * 100) : 0;

  return (
    <div className="progress">
      <span className={`batch-${progress.status}`}>{progress.status}</span>
      <span>
        {progress.crawled} / {progress.sites} crawled, {progress.detected} detected
      </span>
      <div className="progress-track" title={`${share.toFixed(1)}%`}>
        <div className="progress-fill" style={{ width: `${share}%` }} />
      </div>
      <span className="muted">{pace(progress)}</span>
      {progress.error && <span className="error">{progress.error}</span>}
    </div>
  );
}
