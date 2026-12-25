import { existsSync, readFileSync } from "node:fs";
import type { ServerResponse } from "node:http";
import { resolve } from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

type Row = Record<string, unknown>;

const workerTarget = process.env.QE_WORKER ?? "http://localhost:8787";
const localOut = process.env.QE_OUT ? resolve(process.env.QE_OUT) : null;
const workerRoutes = ["/v1", "/api", "/login", "/logout"];

function detectorInfo() {
  const source = readFileSync(resolve(import.meta.dirname, "../internal/detect/attributes.go"), "utf8");
  const signals = [...source.matchAll(/^\t\{"([a-z0-9_]+)", [A-Za-z]+\},$/gm)].flatMap((match) => match[1] ?? []);
  if (signals.length === 0) throw new Error("no signals found in internal/detect/attributes.go");
  return { version: source.match(/const Version = "([^"]+)"/)?.[1] ?? "unknown", signals };
}

function readRows(outDir: string, file: string): Row[] {
  const path = resolve(outDir, file);
  if (!existsSync(path)) return [];
  return readFileSync(path, "utf8")
    .split("\n")
    .filter((line) => line.trim() !== "")
    .map((line) => JSON.parse(line) as Row);
}

function latestByCompany(rows: Row[]): Row[] {
  const latest = new Map<unknown, Row>();
  for (const row of rows) latest.set(row.company_id, row);
  return [...latest.values()];
}

function sendJSON(res: ServerResponse, body: unknown) {
  res.setHeader("content-type", "application/json");
  res.end(JSON.stringify(body));
}

function localBatch(outDir: string): Plugin {
  const progress = () => {
    const crawled = latestByCompany(readRows(outDir, "crawl/sites.jsonl")).length;
    const detected = latestByCompany(readRows(outDir, "detect/crawled_company_attributes.jsonl")).length;
    return { id: "local", status: "done", sites: crawled, llm: false, created_at: "", crawled, detected };
  };

  return {
    name: "local-batch",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const path = new URL(req.url ?? "", "http://local").pathname;
        if (path === "/v1/batches") return sendJSON(res, { batches: [progress()] });
        if (path === "/v1/batches/local") return sendJSON(res, progress());
        if (path === "/v1/batches/local/data") {
          const pageTypeCounts: Record<string, number> = {};
          for (const page of readRows(outDir, "crawl/crawl_pages.jsonl")) {
            const type = String(page.page_type ?? "");
            if (type) pageTypeCounts[type] = (pageTypeCounts[type] ?? 0) + 1;
          }
          return sendJSON(res, {
            batch: progress(),
            sites: latestByCompany([...readRows(outDir, "crawl/sites.jsonl"), ...readRows(outDir, "detect/sites.jsonl")]),
            attributes: latestByCompany(readRows(outDir, "detect/crawled_company_attributes.jsonl")),
            page_type_counts: pageTypeCounts,
          });
        }
        const links = path.match(/^\/v1\/batches\/local\/sites\/(.+)\/links$/);
        if (links?.[1]) {
          const companyId = decodeURIComponent(links[1]);
          return sendJSON(res, { links: readRows(outDir, "crawl/crawl_links.jsonl").filter((row) => row.company_id === companyId) });
        }
        const site = path.match(/^\/v1\/batches\/local\/sites\/([^/]+)$/);
        if (site?.[1]) {
          const companyId = decodeURIComponent(site[1]);
          const owned = (row: Row) => row.company_id === companyId;
          const sites = [...readRows(outDir, "crawl/sites.jsonl"), ...readRows(outDir, "detect/sites.jsonl")].filter(owned);
          return sendJSON(res, {
            site: sites.at(-1) ?? null,
            pages: readRows(outDir, "crawl/crawl_pages.jsonl").filter(owned).map(({ markdown: _markdown, ...page }) => page),
            evidence: readRows(outDir, "detect/crawled_company_attribute_evidence.jsonl").filter(owned),
          });
        }
        const markdown = path.match(/^\/v1\/batches\/local\/pages\/(.+)\/markdown$/);
        if (markdown?.[1]) {
          const pageId = decodeURIComponent(markdown[1]);
          const page = readRows(outDir, "crawl/crawl_pages.jsonl").find((row) => row.page_id === pageId);
          res.setHeader("content-type", "text/plain; charset=utf-8");
          return res.end(typeof page?.markdown === "string" ? page.markdown : "");
        }
        next();
      });
    },
  };
}

export default defineConfig({
  plugins: localOut ? [react(), localBatch(localOut)] : [react()],
  define: { __DETECTOR__: JSON.stringify(detectorInfo()) },
  server: {
    port: 5180,
    proxy: localOut ? undefined : Object.fromEntries(workerRoutes.map((route) => [route, { target: workerTarget, changeOrigin: true }])),
  },
});
