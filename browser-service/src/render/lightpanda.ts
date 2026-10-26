import { execFile } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";
import { z } from "zod";
import { ServiceError } from "../shared/errors.ts";
import type { Cookie } from "../shared/schemas.ts";
import type { RenderRequest, RenderResult } from "./schema.ts";

const run = promisify(execFile);
const maxOutputBytes = 64 << 20;
const terminateGraceMs = 2_000;
const killGraceMs = 5_000;

const waitUntil: Record<RenderRequest["wait_until"], string> = {
  commit: "domcontentloaded",
  domcontentloaded: "domcontentloaded",
  load: "load",
  networkidle: "networkidle",
};

const outputSchema = z.object({
  url: z.string(),
  http_status: z.number(),
  headers: z.array(z.object({ name: z.string(), value: z.string() })),
  content: z.string(),
  error: z.string().nullable(),
});

const jarSchema = z.array(z.object({
  name: z.string(),
  value: z.string(),
  domain: z.string(),
  path: z.string(),
  expires: z.number().optional(),
  secure: z.boolean().optional(),
  httpOnly: z.boolean().optional(),
  sameSite: z.string().optional(),
}));

const sameSite: Record<string, Cookie["same_site"]> = { strict: "Strict", lax: "Lax", none: "None" };

export async function renderLightpanda(executable: string, input: RenderRequest, signal: AbortSignal): Promise<RenderResult> {
  const directory = await mkdtemp(join(tmpdir(), "lightpanda-"));
  try {
    const jar = join(directory, "jar.json");
    const args = [
      "fetch", "--json", "--dump", "html", "--log-level", "fatal",
      "--wait-until", input.settle_ms > 0 ? "networkidle" : waitUntil[input.wait_until],
      "--wait-ms", String(input.timeout_ms),
      "--terminate-ms", String(input.timeout_ms + terminateGraceMs),
      "--cookie-jar", jar,
    ];
    if (input.wait_for !== undefined) args.push("--wait-selector", input.wait_for.selector);
    if (input.proxy_url !== undefined) args.push("--http-proxy", input.proxy_url);
    if (input.cookies.length > 0) {
      const cookies = join(directory, "cookies.json");
      await writeFile(cookies, JSON.stringify(cdpCookies(input)));
      args.push("--cookie", cookies);
    }
    args.push(input.url);
    const output = outputSchema.parse(JSON.parse(await execute(executable, args, input.timeout_ms + terminateGraceMs + killGraceMs, signal)));
    if (output.error !== null) throw new ServiceError(502, "render_failed", `lightpanda: ${output.error}`);
    if (output.http_status === 0) throw new ServiceError(502, "render_failed", `lightpanda: page did not load within ${input.timeout_ms} ms`);
    return {
      status_code: output.http_status,
      final_url: output.url,
      title: "",
      html: output.content,
      user_agent: "",
      headers: headerRecord(output.headers),
      cookies: await readJar(jar),
      replay: { headers: {} },
    };
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
}

async function execute(executable: string, args: string[], timeoutMs: number, signal: AbortSignal): Promise<string> {
  try {
    const { stdout } = await run(executable, args, {
      env: { ...process.env, LIGHTPANDA_DISABLE_TELEMETRY: "true", LIGHTPANDA_DISABLE_CORE_DUMP: "1" },
      maxBuffer: maxOutputBytes,
      timeout: timeoutMs,
      killSignal: "SIGKILL",
      signal,
    });
    return stdout;
  } catch (error: unknown) {
    signal.throwIfAborted();
    const stdout = typeof error === "object" && error !== null && "stdout" in error && typeof error.stdout === "string" ? error.stdout : "";
    if (stdout.startsWith("{")) return stdout;
    throw new ServiceError(502, "render_failed", `lightpanda: ${error instanceof Error ? error.message.split("\n")[0] : "failed"}`);
  }
}

function cdpCookies(input: RenderRequest): ReadonlyArray<Record<string, unknown>> {
  const origin = new URL(input.url);
  return input.cookies.map((cookie) => ({
    name: cookie.name,
    value: cookie.value,
    domain: cookie.domain ?? origin.hostname,
    path: cookie.path ?? "/",
    httpOnly: cookie.http_only ?? false,
    secure: cookie.secure ?? origin.protocol === "https:",
    ...(cookie.expires === undefined ? {} : { expires: cookie.expires }),
    ...(cookie.same_site === undefined ? {} : { sameSite: cookie.same_site }),
  }));
}

async function readJar(path: string): Promise<Cookie[]> {
  const raw = await readFile(path, "utf8").catch(() => "[]");
  return jarSchema.parse(JSON.parse(raw)).map((cookie) => {
    const policy = cookie.sameSite === undefined ? undefined : sameSite[cookie.sameSite.toLowerCase()];
    return {
      name: cookie.name,
      value: cookie.value,
      domain: cookie.domain,
      path: cookie.path,
      ...(cookie.expires === undefined ? {} : { expires: cookie.expires }),
      ...(cookie.httpOnly === undefined ? {} : { http_only: cookie.httpOnly }),
      ...(cookie.secure === undefined ? {} : { secure: cookie.secure }),
      ...(policy === undefined ? {} : { same_site: policy }),
    };
  });
}

function headerRecord(headers: ReadonlyArray<{ name: string; value: string }>): Record<string, string> {
  const record: Record<string, string> = {};
  for (const { name, value } of headers) {
    const key = name.toLowerCase();
    record[key] = record[key] === undefined ? value : `${record[key]}, ${value}`;
  }
  return record;
}
