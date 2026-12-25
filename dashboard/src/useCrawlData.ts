import { useCallback, useEffect, useRef, useState } from "react";
import { apiJSON, batchPath } from "./api";
import type { BatchProgress, BatchStatus, Data } from "./types";

const progressMs = 5_000;
const dataMs = 30_000;

function isActive(status: BatchStatus | undefined): boolean {
  return status === "queued" || status === "running";
}

export function useCrawlData(batchId: string | null) {
  const [data, setData] = useState<Data | null>(null);
  const [progress, setProgress] = useState<BatchProgress | null>(null);
  const [error, setError] = useState("");

  const fail = useCallback((err: unknown) => setError(String(err)), []);

  const load = useCallback(() => {
    if (!batchId) return;
    apiJSON<Data>(batchPath(batchId, "/data"))
      .then((body) => {
        setData(body);
        setProgress(body.batch);
        setError("");
      })
      .catch(fail);
  }, [batchId, fail]);

  useEffect(() => {
    setData(null);
    setProgress(null);
    load();
  }, [load]);

  const status = progress?.status;
  const active = isActive(status);

  useEffect(() => {
    if (!batchId || !active) return;
    const poll = setInterval(() => {
      apiJSON<BatchProgress>(batchPath(batchId)).then(setProgress).catch(fail);
    }, progressMs);
    const refresh = setInterval(load, dataMs);
    return () => {
      clearInterval(poll);
      clearInterval(refresh);
    };
  }, [batchId, active, load, fail]);

  const previous = useRef(status);
  useEffect(() => {
    if (isActive(previous.current) && !isActive(status)) load();
    previous.current = status;
  }, [status, load]);

  return { data, progress, error, load };
}
