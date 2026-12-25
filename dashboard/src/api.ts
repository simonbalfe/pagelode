import { createContext } from "react";

export const BatchContext = createContext("");

export function batchPath(batchId: string, rest = ""): string {
  return `/v1/batches/${encodeURIComponent(batchId)}${rest}`;
}

export async function apiText(path: string): Promise<string> {
  const res = await fetch(path, { credentials: "same-origin" });
  if (res.status === 401) {
    window.location.assign("/");
    throw new Error("Session expired");
  }
  const body = await res.text();
  if (!res.ok) throw new Error(`${res.status}: ${body}`);
  return body;
}

export async function apiJSON<T>(path: string): Promise<T> {
  return JSON.parse(await apiText(path)) as T;
}
