import type { Page } from "patchright";
import type { Log } from "../shared/log.ts";
import type { Answer, Challenge } from "./schema.ts";

const widgetSelector = ".g-recaptcha[data-sitekey], .h-captcha[data-sitekey], .cf-turnstile[data-sitekey], script[src*='recaptcha/api.js?render='], script[src*='recaptcha/enterprise.js?render=']";
const gateTextLimit = 1_500;
const navigationWaitMs = 15_000;

type WidgetChallenge = Extract<Challenge, { vendor: "recaptcha" | "hcaptcha" | "turnstile" }>;

export async function captchaGate(page: Page): Promise<boolean> {
  if (await page.locator(widgetSelector).count().catch(() => 0) === 0) return false;
  const text = await page.locator("body").innerText({ timeout: 2_000 }).catch(() => "");
  return text.trim().length < gateTextLimit;
}

export async function findWidget(page: Page): Promise<WidgetChallenge | undefined> {
  const found = await page.evaluate(() => {
    const scripts = Array.from(document.querySelectorAll<HTMLScriptElement>("script[src*='recaptcha/api.js'], script[src*='recaptcha/enterprise.js']"));
    const enterprise = scripts.some((script) => script.src.includes("/enterprise.js"));
    const hcaptcha = document.querySelector(".h-captcha[data-sitekey]");
    if (hcaptcha !== null) return { vendor: "hcaptcha", sitekey: hcaptcha.getAttribute("data-sitekey") ?? "" } as const;
    const turnstile = document.querySelector(".cf-turnstile[data-sitekey]");
    if (turnstile !== null) return { vendor: "turnstile", sitekey: turnstile.getAttribute("data-sitekey") ?? "" } as const;
    const recaptcha = document.querySelector(".g-recaptcha[data-sitekey]");
    if (recaptcha !== null) {
      const dataS = recaptcha.getAttribute("data-s");
      return { vendor: "recaptcha", version: "v2", enterprise, sitekey: recaptcha.getAttribute("data-sitekey") ?? "", ...(dataS === null ? {} : { data_s: dataS }) } as const;
    }
    for (const script of scripts) {
      const render = new URL(script.src).searchParams.get("render");
      if (render !== null && render !== "explicit") return { vendor: "recaptcha", version: "v3", enterprise, sitekey: render } as const;
    }
    return null;
  }).catch(() => null);
  if (found === null || found.sitekey === "") return undefined;
  return found;
}

export async function injectAnswer(page: Page, answer: Answer, log: Log): Promise<void> {
  const navigated = page.waitForNavigation({ timeout: navigationWaitMs, waitUntil: "domcontentloaded" }).then(() => true, () => false);
  const submitted = await page.evaluate(({ vendor, token }) => {
    const field = vendor === "turnstile" ? "cf-turnstile-response" : "g-recaptcha-response";
    document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>(`[name="${field}"], #${field}`).forEach((element) => {
      element.value = token;
    });
    const widget = document.querySelector(vendor === "turnstile" ? ".cf-turnstile" : ".g-recaptcha");
    const callbackName = widget?.getAttribute("data-callback");
    const callback: unknown = callbackName ? Reflect.get(window, callbackName) : undefined;
    if (typeof callback === "function") {
      callback(token);
      return true;
    }
    const form = widget?.closest("form") ?? document.querySelector(`[name="${field}"]`)?.closest("form");
    if (form instanceof HTMLFormElement) {
      form.submit();
      return true;
    }
    const config: unknown = Reflect.get(window, "___grecaptcha_cfg");
    const clients: unknown = config !== null && typeof config === "object" ? Reflect.get(config, "clients") : undefined;
    if (vendor !== "recaptcha" || clients === null || typeof clients !== "object") return false;
    const find = (value: unknown, depth: number): ((answer: string) => unknown) | undefined => {
      if (depth > 4 || value === null || typeof value !== "object" || value instanceof Node || value instanceof Window) return undefined;
      for (const [key, child] of Object.entries(value)) {
        if (key === "callback" && typeof child === "function") return (answer: string) => Reflect.apply(child, undefined, [answer]);
        const nested = find(child, depth + 1);
        if (nested !== undefined) return nested;
      }
      return undefined;
    };
    for (const client of Object.values(clients)) {
      const found = find(client, 0);
      if (found !== undefined) {
        found(token);
        return true;
      }
    }
    return false;
  }, answer).catch((error: unknown) => {
    log("captcha_inject_failed", { vendor: answer.vendor, message: error instanceof Error ? error.message : String(error) });
    return false;
  });
  const moved = submitted && await navigated;
  log("captcha_injected", { vendor: answer.vendor, submitted, navigated: moved, url: page.url() });
  if (moved) await page.waitForLoadState("load", { timeout: navigationWaitMs }).catch(() => undefined);
}
