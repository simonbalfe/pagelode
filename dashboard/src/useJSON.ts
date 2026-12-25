import { useEffect, useState } from "react";
import { apiJSON } from "./api";

export function useJSON<T>(path: string | null): { data: T | null; error: string } {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    setData(null);
    setError("");
    if (!path) return;
    let current = true;
    apiJSON<T>(path)
      .then((body) => {
        if (current) setData(body);
      })
      .catch((err: unknown) => {
        if (current) setError(String(err));
      });
    return () => {
      current = false;
    };
  }, [path]);

  return { data, error };
}
