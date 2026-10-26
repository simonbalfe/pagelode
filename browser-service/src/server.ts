import { serve, type WebSocketServerLike } from "@hono/node-server";
import { once } from "node:events";
import { join } from "node:path";
import { WebSocketServer } from "ws";
import { createApp } from "./app.ts";
import { loadConfig } from "./config.ts";
import { Identities } from "./identities/pool.ts";
import { ProfileLocks } from "./profiles/locks.ts";
import { Renderer } from "./render/renderer.ts";
import { Sessions } from "./sessions/sessions.ts";
import { Limiter } from "./shared/limiter.ts";
import { createLog } from "./shared/log.ts";

const config = loadConfig(process.env);
const log = createLog(config.debug);
const limiter = new Limiter(config.concurrency, config.maxWaiting);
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

async function stop(): Promise<void> {
  if (state.shuttingDown) return;
  state.shuttingDown = true;
  const closed = once(server, "close");
  server.close();
  for (const socket of websockets.clients) socket.close(1001, "service is stopping");
  await closed;
  await sessions.closeAll();
  await identities.close();
  process.exit(0);
}

process.once("SIGTERM", () => void stop());
process.once("SIGINT", () => void stop());
