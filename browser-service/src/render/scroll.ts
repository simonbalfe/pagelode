import { setTimeout as sleep } from "node:timers/promises";
import type { Page } from "patchright";
import type { Log } from "../shared/log.ts";
import type { ScrollOptions } from "./schema.ts";

const scrollStepFraction = 0.9;
const heightPollMs = 250;
const heightStablePolls = 3;
const heightSettleLimitMs = 4_000;
const stableStepsToStop = 2;

type Position = { height: number; offset: number; viewport: number };

export async function scrollToLoad(page: Page, options: ScrollOptions, budgetLeft: () => boolean, log: Log): Promise<void> {
  await settleHeight(page, budgetLeft);
  await page.evaluate(() => {
    for (const element of [document.documentElement, document.body]) {
      element.style.setProperty("overflow", "auto", "important");
      element.style.setProperty("height", "auto", "important");
      element.style.setProperty("position", "static", "important");
    }
  }).catch(() => undefined);
  let steps = 0;
  let stable = 0;
  let position = await measure(page);
  while (position !== undefined && steps < options.max_steps && budgetLeft()) {
    const before = position;
    await page.evaluate((distance) => {
      window.scrollBy(0, distance);
      document.body.scrollBy(0, distance);
    }, Math.round(before.viewport * scrollStepFraction)).catch(() => undefined);
    steps += 1;
    await sleep(options.step_wait_ms);
    position = await measure(page);
    if (position === undefined) break;
    stable = position.height <= before.height && position.offset <= before.offset ? stable + 1 : 0;
    if (stable >= stableStepsToStop) break;
  }
  log("scroll_complete", { steps, height: position?.height ?? 0, offset: position?.offset ?? 0 });
}

async function settleHeight(page: Page, budgetLeft: () => boolean): Promise<void> {
  const deadline = Date.now() + heightSettleLimitMs;
  let last = -1;
  let same = 0;
  while (same < heightStablePolls && Date.now() < deadline && budgetLeft()) {
    const position = await measure(page);
    if (position === undefined) return;
    same = position.height === last ? same + 1 : 0;
    last = position.height;
    await sleep(heightPollMs);
  }
}

async function measure(page: Page): Promise<Position | undefined> {
  return await page.evaluate(() => ({
    height: Math.max(document.documentElement.scrollHeight, document.body.scrollHeight),
    offset: Math.round(Math.max(window.scrollY, document.documentElement.scrollTop, document.body.scrollTop)),
    viewport: window.innerHeight,
  })).catch(() => undefined);
}
