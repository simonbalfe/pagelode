import { serve, type WebSocketServerLike } from "@hono/node-server";
import { rm } from "node:fs/promises";
import { join } from "node:path";
import { WebSocketServer } from "ws";
import { createApp } from "./app.ts";
import { killOrphanBrowsers } from "./browser/reap.ts";
import { loadConfig } from "./config.ts";
import { Identities } from "./identities/pool.ts";
import { ProfileLocks } from "./profiles/locks.ts";
import { Renderer } from "./render/renderer.ts";
import { Sessions } from "./sessions/sessions.ts";
import { Limiter } from "./shared/limiter.ts";
import { createLog } from "./shared/log.ts";

const shutdownDeadlineMs = 25_000;
const config = loadConfig(process.env);
const log = createLog(config.debug);
const limiter = new Limiter(config.concurrency, config.maxWaiting);
await killOrphanBrowsers([config.dataDirectory, config.profilesDirectory], log);
await rm(config.sessionsDirectory, { recursive: true, force: true, maxRetries: 3, retryDelay: 200 });
const lightpandaLimiter = new Limiter(config.lightpandaConcurrency, config.maxWaiting);
const locks = new ProfileLocks();
const identities = new Identities(config, log);
const sessions = new Sessions(config, locks, log);
const state = { shuttingDown: false };

const app = createApp({
  token: config.token,
  publicDirectory: join(import.meta.dirname, "..", "public"),
  renderer: new Renderer(config, limiter, lightpandaLimiter, locks, identities, log),
  sessions,
  identities,
  limiter,
  state,
  log,
});

const websockets = new WebSocketServer({ noServer: true });
const server = serve({ fetch: app.fetch, hostname: config.host, port: config.port, websocket: { server: websockets as WebSocketServerLike } }, (address) => {
  const host = address.family === "IPv6" ? `[${address.address}]` : address.address;
  process.stderr.write(`${JSON.stringify({ component: "browser-service", event: "listening", url: `http://${host}:${address.port}/` })}\n`);
});

async function stop(reason: string, code: number): Promise<void> {
  if (state.shuttingDown) return;
  state.shuttingDown = true;
  log("shutdown", { reason });
  setTimeout(() => process.exit(code === 0 ? 1 : code), shutdownDeadlineMs).unref();
  server.close();
  for (const socket of websockets.clients) socket.close(1001, "service is stopping");
  await Promise.all([sessions.closeAll(), identities.close()]);
  process.exit(code);
}

const closedTarget = /Protocol error \(|Target page, context or browser has been closed|Target closed|session closed|Browser has been closed|has been disconnected/;

function survivable(error: unknown): boolean {
  return error instanceof Error && closedTarget.test(error.message);
}

function crash(event: string, error: unknown): void {
  process.stderr.write(`${JSON.stringify({ component: "browser-service", event, message: error instanceof Error ? error.stack ?? error.message : String(error) })}\n`);
  void stop(event, 1);
}

for (const signal of ["SIGTERM", "SIGINT", "SIGHUP"] as const) process.once(signal, () => void stop(signal, 0));
process.on("uncaughtException", (error) => crash("uncaught_exception", error));
process.on("unhandledRejection", (error) => {
  if (survivable(error)) {
    process.stderr.write(`${JSON.stringify({ component: "browser-service", event: "unhandled_rejection_survived", message: error instanceof Error ? error.message : String(error) })}\n`);
    return;
  }
  crash("unhandled_rejection", error);
});
