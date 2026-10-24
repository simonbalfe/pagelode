import type { Page } from "patchright";
import type { ScrollOptions } from "./schema.ts";

const scrollStepFraction = 0.9;

export async function scrollToLoad(page: Page, options: ScrollOptions, budgetLeft: () => boolean): Promise<void> {
  for (let step = 0; step < options.max_steps && budgetLeft(); step += 1) {
    const before = await page.evaluate((fraction) => {
      const height = document.documentElement.scrollHeight;
      window.scrollBy(0, Math.round(window.innerHeight * fraction));
      return height;
    }, scrollStepFraction).catch(() => undefined);
    if (before === undefined) return;
    await Bun.sleep(options.step_wait_ms);
    const after = await page.evaluate(() => ({
      height: document.documentElement.scrollHeight,
      atBottom: window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 2,
    })).catch(() => undefined);
    if (after === undefined || (after.height <= before && after.atBottom)) return;
  }
}
