import { createHash } from "node:crypto";
import type { Page, Route } from "patchright";
import type { Log } from "../shared/log.ts";
import type { Variant } from "./schema.ts";

const maxVariants = 3;
const clickTimeoutMs = 3_000;
const clickSettleMs = 1_500;
const deadlineReserveMs = 3_000;
const navigationTimeoutMs = 5_000;
const maxLabelLength = 60;
const maxContextLength = 160;
const maxContextAncestors = 4;
const maxProxyAncestors = 3;
const defaultLabel = "default";
const monthlyPattern = "\\b(monthly|per month|billed monthly)\\b|^months?$";
const annualPattern = "\\b(annual|annually|yearly|per year|billed yearly|billed annually)\\b|^years?$";
const unsafePattern = "\\b(buy|checkout|purchase|subscribe|sign ?up|sign ?in|log ?in|get started|start|trial|contact|demo|book|order|cart|download|pay now|choose|upgrade|register|try)\\b|[$€£¥]\\s*\\d";
const controlSelector = [
  "button",
  "a[href]",
  "label",
  "input[type=\"radio\"]",
  "input[type=\"checkbox\"]",
  "[role=\"tab\"]",
  "[role=\"button\"]",
  "[role=\"switch\"]",
  "[role=\"radio\"]",
  "[role=\"checkbox\"]",
  "[role=\"option\"]",
  "[role=\"menuitemradio\"]",
  "[aria-pressed]",
  "[aria-checked]",
  "[aria-selected]",
].join(", ");
const switchSelector = "[role=\"switch\"], [role=\"checkbox\"], input[type=\"checkbox\"]";
const genericSelector = "li, span, div, p, a:not([href])";
const elementStash = "pagelodeToggleElements";
const clickableStash = "pagelodeToggleClickables";

export type ToggleEnvironment = {
  readonly deadline: number;
  readonly quiet: (maxMs: number) => Promise<void>;
  readonly log: Log;
};

type Period = "monthly" | "annual";
type GroupTarget = { index: number; period: Period; active: boolean };
type Plan =
  | { kind: "group"; targets: GroupTarget[] }
  | { kind: "switch"; index: number; off: Period; on: Period; checked: boolean };
type DiscoverArguments = {
  monthly: string;
  annual: string;
  unsafe: string;
  controls: string;
  switches: string;
  generic: string;
  maxLabel: number;
  maxContext: number;
  maxContextAncestors: number;
  maxProxyAncestors: number;
  elements: string;
  clickables: string;
};
type StashArguments = { stash: string; index: number };
type Capture = { hash: string; label: string; html: string };

const discoverArguments: DiscoverArguments = {
  monthly: monthlyPattern,
  annual: annualPattern,
  unsafe: unsafePattern,
  controls: controlSelector,
  switches: switchSelector,
  generic: genericSelector,
  maxLabel: maxLabelLength,
  maxContext: maxContextLength,
  maxContextAncestors,
  maxProxyAncestors,
  elements: elementStash,
  clickables: clickableStash,
};

export async function captureToggles(page: Page, environment: ToggleEnvironment): Promise<Variant[]> {
  const { log } = environment;
  const closePopup = (popup: Page): void => {
    void popup.close().catch(() => log("toggle_popup_close_failed"));
  };
  const guard = (route: Route): void => {
    const blocked = mainNavigation(page, route);
    if (blocked) log("toggle_navigation_blocked", { url: route.request().url() });
    const settled = blocked ? route.abort("aborted") : route.fallback();
    settled.catch(() => undefined);
  };
  page.on("popup", closePopup);
  await page.route("**/*", guard);
  try {
    const captures = await toggle(page, environment);
    log("toggles_complete", { variants: captures.length, labels: captures.map(({ label }) => label) });
    return captures.map(({ label, html }) => ({ label, html }));
  } finally {
    page.off("popup", closePopup);
    await page.unroute("**/*", guard).catch(() => log("toggle_unroute_failed"));
  }
}

async function toggle(page: Page, environment: ToggleEnvironment): Promise<Capture[]> {
  const { deadline, quiet, log } = environment;
  const start = page.url();
  const budgetLeft = (): boolean => Date.now() < deadline - deadlineReserveMs;
  const plan = await page.evaluate(discoverToggles, discoverArguments).catch(() => null);
  const initial = await page.evaluate(() => document.documentElement.outerHTML).catch(() => undefined);
  if (plan === null || initial === undefined) return [];
  const known = plan.kind === "switch" || plan.targets.some(({ active }) => active);
  const initialLabel = plan.kind === "switch" ? (plan.checked ? plan.on : plan.off) : plan.targets.find(({ active }) => active)?.period ?? defaultLabel;
  const captures: Capture[] = [{ hash: createHash("sha256").update(initial).digest("hex"), label: initialLabel, html: initial }];
  let resolved = known;
  const clickAndCapture = async (index: number, label: string): Promise<boolean> => {
    await clickTarget(page, index, log);
    await quiet(clickSettleMs);
    if (!sameDocument(page.url(), start)) {
      log("toggle_url_changed", { from: start, to: page.url() });
      await page.goBack({ timeout: Math.min(navigationTimeoutMs, Math.max(1_000, deadline - Date.now())), waitUntil: "commit" }).catch(() => null);
      return false;
    }
    const html = await page.evaluate(() => document.documentElement.outerHTML).catch(() => undefined);
    if (html === undefined) return false;
    log("toggle_clicked", { label });
    const hash = createHash("sha256").update(html).digest("hex");
    const existing = captures.find((capture) => capture.hash === hash);
    if (existing === undefined) {
      if (captures.length < maxVariants) captures.push({ hash, label, html });
    } else if (existing === captures[0] && !resolved) {
      existing.label = label;
      resolved = true;
    }
    return true;
  };
  if (plan.kind === "switch") {
    if (budgetLeft()) await clickAndCapture(plan.index, plan.checked ? plan.off : plan.on);
    return captures;
  }
  const order = plan.targets.filter(({ active }) => !known || !active).map(({ period }) => period);
  for (const period of order) {
    if (!budgetLeft() || page.isClosed()) break;
    const current = await page.evaluate(discoverToggles, discoverArguments).catch(() => null);
    const target = current?.kind === "group" ? current.targets.find((candidate) => candidate.period === period) : undefined;
    if (target === undefined) {
      log("toggle_target_missing", { period });
      continue;
    }
    if (!(await clickAndCapture(target.index, period))) break;
  }
  const [first, second] = captures;
  if (!resolved && first !== undefined && second !== undefined && captures.length === 2) first.label = second.label === "annual" ? "monthly" : "annual";
  return captures;
}

async function clickTarget(page: Page, index: number, log: Log): Promise<void> {
  const handle = await page.evaluateHandle(stashedElement, { stash: clickableStash, index }).catch(() => undefined);
  try {
    const element = handle?.asElement() ?? null;
    const clicked = element === null ? false : await element.click({ timeout: clickTimeoutMs }).then(() => true, () => false);
    if (clicked) return;
    log("toggle_click_fallback", { index });
    await page.evaluate(clickStashedElement, { stash: elementStash, index }).catch(() => log("toggle_click_failed", { index }));
  } finally {
    await handle?.dispose().catch(() => undefined);
  }
}

function mainNavigation(page: Page, route: Route): boolean {
  const request = route.request();
  try {
    return request.isNavigationRequest() && request.frame() === page.mainFrame();
  } catch {
    return false;
  }
}

function sameDocument(current: string, start: string): boolean {
  try {
    const a = new URL(current);
    const b = new URL(start);
    return a.origin === b.origin && a.pathname === b.pathname;
  } catch {
    return false;
  }
}

function stashedElement(args: StashArguments): Element | null {
  const list: unknown = Reflect.get(globalThis, args.stash);
  const value: unknown = Array.isArray(list) ? list[args.index] : undefined;
  return value instanceof Element ? value : null;
}

function clickStashedElement(args: StashArguments): void {
  const list: unknown = Reflect.get(globalThis, args.stash);
  const value: unknown = Array.isArray(list) ? list[args.index] : undefined;
  if (value instanceof HTMLElement) value.click();
}

function discoverToggles(args: DiscoverArguments): Plan | null {
  const monthly = new RegExp(args.monthly, "i");
  const annual = new RegExp(args.annual, "i");
  const unsafe = new RegExp(args.unsafe, "i");
  const activeClass = /(^|[-_])(active|selected|current|checked)$/i;
  const skippedText: Record<string, true> = { SCRIPT: true, STYLE: true, NOSCRIPT: true, TEMPLATE: true };
  const textOf = (node: Node): string => {
    const parts: string[] = [];
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    for (let current = walker.nextNode(); current !== null; current = walker.nextNode()) {
      if (current.parentElement !== null && skippedText[current.parentElement.tagName] === true) continue;
      parts.push(current.nodeValue ?? "");
    }
    return parts.join(" ");
  };
  const clean = (value: string | null | undefined): string => (value ?? "").replace(/\s+/g, " ").trim();
  const visible = (element: Element): boolean => element.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) && element.getClientRects().length > 0 && getComputedStyle(element).pointerEvents !== "none";
  const blocked = (element: Element): boolean => element.closest("[inert], [hidden]") !== null || element.matches(":disabled, [aria-disabled=\"true\"]");
  const navigates = (element: Element): boolean => {
    const link = element.closest<HTMLAnchorElement>("a[href]");
    if (link === null || link.protocol === "javascript:") return false;
    const without = (value: string): string => value.split("#")[0] ?? "";
    return without(link.href) !== without(location.href);
  };
  const labelOf = (element: Element): string => {
    const parts = [element.getAttribute("aria-label"), element.getAttribute("title"), textOf(element)];
    if (element instanceof HTMLInputElement) {
      if (element.type === "radio") parts.push(element.value);
      for (const label of element.labels ?? []) parts.push(textOf(label));
    }
    return clean(parts.map(clean).join(" "));
  };
  const periodOf = (text: string): Period | undefined => {
    const isMonthly = monthly.test(text);
    if (isMonthly === annual.test(text)) return undefined;
    return isMonthly ? "monthly" : "annual";
  };
  const checkboxOf = (element: Element): HTMLInputElement | undefined => {
    if (element instanceof HTMLInputElement) return element.type === "checkbox" ? element : undefined;
    if (element instanceof HTMLLabelElement && element.control instanceof HTMLInputElement && element.control.type === "checkbox") return element.control;
    return undefined;
  };
  const isActive = (element: Element): boolean => {
    if (element.getAttribute("aria-selected") === "true" || element.getAttribute("aria-checked") === "true" || element.getAttribute("aria-pressed") === "true") return true;
    const current = element.getAttribute("aria-current");
    if (current !== null && current !== "false") return true;
    if (element instanceof HTMLInputElement) return element.checked;
    if (element instanceof HTMLLabelElement && element.control instanceof HTMLInputElement) return element.control.checked;
    if (element.querySelector("input:checked") !== null) return true;
    const state = element.getAttribute("data-state");
    if (state === "active" || state === "checked" || state === "on") return true;
    return [...element.classList].some((name) => activeClass.test(name));
  };
  const switchState = (element: Element): boolean | undefined => {
    for (const name of ["aria-checked", "aria-pressed"]) {
      const value = element.getAttribute(name);
      if (value === "true") return true;
      if (value === "false") return false;
    }
    if (element instanceof HTMLInputElement) return element.checked;
    const input = element.querySelector<HTMLInputElement>("input[type=\"checkbox\"]");
    if (input !== null) return input.checked;
    const state = element.getAttribute("data-state");
    if (state === "checked" || state === "on" || state === "active") return true;
    if (state === "unchecked" || state === "off" || state === "inactive") return false;
    return [...element.classList].some((name) => activeClass.test(name)) ? true : undefined;
  };
  const clickableOf = (element: Element): Element | undefined => {
    if (visible(element)) return element;
    if (!(element instanceof HTMLInputElement)) return undefined;
    for (const label of element.labels ?? []) {
      if (visible(label)) return label;
    }
    let node = element.parentElement;
    for (let depth = 0; node !== null && depth < args.maxProxyAncestors; node = node.parentElement, depth += 1) {
      if (visible(node)) return node;
    }
    return undefined;
  };
  const adjacentPeriods = (element: Element): { off: Period; on: Period } | undefined => {
    let node: Element | null = element;
    for (let depth = 0; node !== null && depth <= args.maxContextAncestors; node = node.parentElement, depth += 1) {
      const text = clean(textOf(node));
      if (text.length > args.maxContext) return undefined;
      const monthlyAt = text.search(monthly);
      const annualAt = text.search(annual);
      if (monthlyAt < 0 || annualAt < 0) continue;
      return monthlyAt < annualAt ? { off: "monthly", on: "annual" } : { off: "annual", on: "monthly" };
    }
    return undefined;
  };

  const elements: Element[] = [];
  const clickables: Element[] = [];
  Reflect.set(globalThis, args.elements, elements);
  Reflect.set(globalThis, args.clickables, clickables);
  const stash = (element: Element, clickable: Element): number => {
    elements.push(element);
    return clickables.push(clickable) - 1;
  };

  const scan = (selector: string, generic: boolean): Plan | null => {
    const group = new Map<Period, GroupTarget>();
    let toggle: Plan | undefined;
    for (const element of document.querySelectorAll(selector)) {
      if (blocked(element) || navigates(element)) continue;
      if (generic && (element.closest(args.controls) !== null || element.querySelector(args.controls) !== null)) continue;
      const label = labelOf(element);
      if (label.length > args.maxLabel || unsafe.test(label)) continue;
      if (generic && getComputedStyle(element).cursor !== "pointer") continue;
      const checkbox = checkboxOf(element);
      const switchLike = checkbox !== undefined || element.matches(args.switches);
      const period = periodOf(label);
      if (!switchLike && period !== undefined) {
        if (group.has(period)) continue;
        const clickable = clickableOf(element);
        if (clickable === undefined) continue;
        group.set(period, { index: stash(element, clickable), period, active: isActive(element) });
        continue;
      }
      if (toggle !== undefined || (!switchLike && label.length > 0)) continue;
      const sides = period === undefined ? adjacentPeriods(element) : { off: period === "annual" ? "monthly" as const : "annual" as const, on: period };
      if (sides === undefined) continue;
      const target = checkbox ?? element;
      const clickable = clickableOf(target);
      if (clickable === undefined) continue;
      toggle = { kind: "switch", index: stash(target, clickable), off: sides.off, on: sides.on, checked: switchState(target) ?? false };
    }
    const targets = [...group.values()].sort((a, b) => a.index - b.index);
    if (targets.length > 1) return { kind: "group", targets };
    if (toggle !== undefined) return toggle;
    if (targets.length === 1) return { kind: "group", targets };
    return null;
  };

  return scan(args.controls, false) ?? scan(args.generic, true);
}
