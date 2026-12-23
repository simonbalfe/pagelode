import { execFile } from "node:child_process";
import { readlink, rm } from "node:fs/promises";
import { hostname } from "node:os";
import { join, resolve, sep } from "node:path";
import { promisify } from "node:util";
import type { Log } from "../shared/log.ts";

const run = promisify(execFile);

export async function killOrphanBrowsers(roots: ReadonlyArray<string>, log: Log): Promise<void> {
  const prefixes = roots.filter((root) => root !== "").map((root) => resolve(root) + sep);
  const listing = await run("ps", ["-axo", "pid=,ppid=,command="], { maxBuffer: 32 << 20 }).then(({ stdout }) => stdout, () => "");
  const processes = listing.split("\n").flatMap((line) => {
    const match = /^\s*(\d+)\s+(\d+)\s+(.*)$/.exec(line);
    if (match === null) return [];
    const command = match[3] ?? "";
    const browser = prefixes.some((prefix) => command.includes(`--user-data-dir=${prefix}`));
    const crashpad = prefixes.some((prefix) => command.includes(`--database=${prefix}`));
    return browser || crashpad ? [{ pid: Number(match[1]), orphan: match[2] === "1", browser }] : [];
  });
  const liveBrowsers = processes.some((entry) => entry.browser && !entry.orphan);
  for (const { pid, orphan, browser } of processes) {
    if (pid === process.pid || !orphan || (!browser && liveBrowsers)) continue;
    try {
      process.kill(pid, "SIGKILL");
      log("orphan_browser_killed", { pid });
    } catch {
      continue;
    }
  }
}

export async function killProfileOwner(directory: string): Promise<void> {
  const owner = await readlink(join(directory, "SingletonLock")).catch(() => "");
  const separator = owner.lastIndexOf("-");
  const pid = Number(owner.slice(separator + 1));
  if (separator <= 0 || owner.slice(0, separator) !== hostname() || !Number.isInteger(pid) || pid <= 0) return;
  try {
    process.kill(-pid, "SIGKILL");
  } catch {
    try {
      process.kill(pid, "SIGKILL");
    } catch {
      return;
    }
  }
}

export async function clearForeignProfileLock(directory: string): Promise<void> {
  const owner = await readlink(join(directory, "SingletonLock")).catch(() => "");
  const separator = owner.lastIndexOf("-");
  if (separator <= 0 || owner.slice(0, separator) === hostname()) return;
  await Promise.all(["SingletonLock", "SingletonCookie", "SingletonSocket"].map((name) => rm(join(directory, name), { force: true })));
}
