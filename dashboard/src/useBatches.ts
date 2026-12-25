import { useCallback, useEffect, useState } from "react";
import { apiJSON } from "./api";
import type { Batch } from "./types";

const refreshMs = 15_000;

export function useBatches() {
  const [batches, setBatches] = useState<Batch[] | null>(null);
  const [selected, setSelected] = useState<string | null>(() => new URLSearchParams(window.location.search).get("batch"));
  const [error, setError] = useState("");

  const load = useCallback(() => {
    apiJSON<{ batches: Batch[] }>("/v1/batches")
      .then((body) => {
        setBatches(body.batches);
        setError("");
      })
      .catch((err: unknown) => setError(String(err)));
  }, []);

  useEffect(() => {
    load();
    const timer = setInterval(load, refreshMs);
    return () => clearInterval(timer);
  }, [load]);

  const select = (id: string) => {
    setSelected(id);
    const url = new URL(window.location.href);
    url.searchParams.set("batch", id);
    window.history.replaceState(null, "", url);
  };

  const current = selected ?? batches?.[0]?.id ?? null;

  return { batches, current, select, error };
}
