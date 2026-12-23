import { chromium, type BrowserContext } from "patchright";
import type { Config } from "../config.ts";
import type { Log } from "../shared/log.ts";
import { personaLaunch, resolvePersona, writePreferences, type Persona } from "./persona.ts";
import { clearForeignProfileLock } from "./reap.ts";

type PersistentContextOptions = NonNullable<Parameters<typeof chromium.launchPersistentContext>[1]>;
type LaunchOptions = NonNullable<Parameters<typeof chromium.launch>[0]>;
type ProxySettings = NonNullable<PersistentContextOptions["proxy"]>;

const launchTimeoutMs = 30_000;

let userAgentProbe: Promise<string> | undefined;

export type LaunchRequest = {
  readonly directory: string;
  readonly proxyURL: string | undefined;
  readonly headless: boolean;
  readonly args?: ReadonlyArray<string>;
};

export type LaunchedBrowser = {
  readonly context: BrowserContext;
  readonly persona: Persona;
};

export async function launchBrowser(config: Config, log: Log, request: LaunchRequest): Promise<LaunchedBrowser> {
  const persona = await resolvePersona(request.proxyURL, log);
  await writePreferences(request.directory, persona, request.proxyURL !== undefined);
  await clearForeignProfileLock(request.directory);
  const { env, args } = personaLaunch(persona);
  const userAgent = request.headless ? [`--user-agent=${await headedUserAgent(config)}`] : [];
  const options: PersistentContextOptions = {
    headless: request.headless,
    timeout: launchTimeoutMs,
    viewport: null,
    serviceWorkers: "block",
    args: [...config.chromeArgs, ...memoryArgs(config), ...(request.args ?? []), ...args, ...userAgent],
  };
  if (config.executablePath !== "") options.executablePath = config.executablePath;
  if (config.channel !== "") options.channel = config.channel;
  if (Object.keys(env).length > 0) options.env = { ...process.env, ...env };
  if (request.proxyURL !== undefined) options.proxy = proxySettings(request.proxyURL);
  const context = await chromium.launchPersistentContext(request.directory, options);
  return { context, persona };
}

function memoryArgs(config: Config): string[] {
  const args = config.diskCacheMB > 0 ? [`--disk-cache-size=${config.diskCacheMB << 20}`] : [];
  if (config.sharedRenderers > 0) args.push("--disable-site-isolation-trials", `--renderer-process-limit=${config.sharedRenderers}`);
  return args;
}

function headedUserAgent(config: Config): Promise<string> {
  userAgentProbe ??= probeUserAgent(config).catch((error: unknown) => {
    userAgentProbe = undefined;
    throw error;
  });
  return userAgentProbe;
}

async function probeUserAgent(config: Config): Promise<string> {
  const options: LaunchOptions = { headless: true, timeout: launchTimeoutMs, args: [...config.chromeArgs] };
  if (config.executablePath !== "") options.executablePath = config.executablePath;
  if (config.channel !== "") options.channel = config.channel;
  const browser = await chromium.launch(options);
  try {
    const page = await browser.newPage();
    const userAgent: string = await page.evaluate(() => navigator.userAgent);
    return userAgent.replace("HeadlessChrome/", "Chrome/");
  } finally {
    await browser.close();
  }
}

function proxySettings(raw: string): ProxySettings {
  const parsed = new URL(raw);
  const settings: ProxySettings = { server: `${parsed.protocol}//${parsed.host}` };
  if (parsed.username !== "") settings.username = decodeURIComponent(parsed.username);
  if (parsed.password !== "") settings.password = decodeURIComponent(parsed.password);
  return settings;
}
