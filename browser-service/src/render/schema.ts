import { z } from "zod";
import { cookieSchema, httpUrlSchema, identityKeySchema, optionalField, profileNameSchema, proxyUrlSchema, type Cookie } from "../shared/schemas.ts";
import type { Replay } from "./replay.ts";

const maxCaptureRequests = 200;
const maxCaptureBodyBytes = 256 << 10;
const maxCaptureTotalBytes = 2 << 20;

const captureSchema = z.object({
  wait_ms: z.number().int().min(100).max(10_000),
  max_requests: z.number().int().min(1).max(maxCaptureRequests).default(maxCaptureRequests),
  max_body_bytes: z.number().int().min(1).max(maxCaptureBodyBytes).default(maxCaptureBodyBytes),
  max_total_bytes: z.number().int().min(1).max(maxCaptureTotalBytes).default(maxCaptureTotalBytes),
});

const waitForSchema = z.object({
  selector: z.string().min(1).max(500),
  timeout_ms: z.number().int().min(100).max(30_000).default(10_000),
});

const exploreSchema = z.object({
  max_clicks: z.number().int().min(0).max(50).default(10),
});

const scrollSchema = z.object({
  max_steps: z.number().int().min(1).max(50).default(12),
  step_wait_ms: z.number().int().min(100).max(5_000).default(500),
});

const answerSchema = z.object({
  vendor: z.enum(["recaptcha", "turnstile"]),
  token: z.string().min(1).max(20_000),
});

export const renderRequestSchema = z.object({
  engine: z.enum(["chrome", "lightpanda"]).default("chrome"),
  url: httpUrlSchema,
  timeout_ms: z.number().int().min(1_000).max(120_000).default(45_000),
  wait_until: z.enum(["commit", "domcontentloaded", "load", "networkidle"]).default("domcontentloaded"),
  settle_ms: z.number().int().min(0).max(10_000).default(2_000),
  wait_for: waitForSchema.optional(),
  cookies: z.array(cookieSchema).max(500).default([]),
  proxy_url: optionalField(proxyUrlSchema),
  settle_challenge: z.boolean().default(true),
  solve_captcha: z.boolean().default(true),
  answer: answerSchema.optional(),
  capture: captureSchema.optional(),
  explore: exploreSchema.optional(),
  scroll: scrollSchema.optional(),
  block_resources: z.boolean().default(false),
  block_assets: z.boolean().default(false),
  toggles: z.boolean().default(false),
  profile: optionalField(profileNameSchema),
  identity: optionalField(identityKeySchema),
}).refine((request) => request.engine === "chrome" || (request.capture === undefined && request.explore === undefined && request.scroll === undefined && !request.toggles && request.profile === undefined && request.identity === undefined), {
  message: "lightpanda renders take no capture, explore, scroll, toggles, profile, or identity",
  path: ["engine"],
});

export type RenderRequest = z.infer<typeof renderRequestSchema>;

export type CaptureLimits = z.infer<typeof captureSchema>;

export type ExploreOptions = z.infer<typeof exploreSchema>;

export type ScrollOptions = z.infer<typeof scrollSchema>;

export type Exchange = {
  id: string;
  url: string;
  method: string;
  resource_type: string;
  frame_id?: string;
  initiator?: string;
  started_ms: number;
  request_headers: Record<string, string>;
  request_body: string;
  status: number;
  mime_type: string;
  response_headers: Record<string, string>;
  response_body: string;
  truncated: boolean;
  error: string;
};

export type Traffic = {
  entries: Exchange[];
  dropped: number;
  duration_ms: number;
};

export type Answer = z.infer<typeof answerSchema>;

export type Challenge =
  | { vendor: "datadome"; url?: string }
  | { vendor: "recaptcha"; sitekey: string; version: "v2" | "v3"; enterprise: boolean; data_s?: string }
  | { vendor: "hcaptcha"; sitekey: string }
  | { vendor: "turnstile"; sitekey: string }
  | { vendor: "cloudflare" };

export type Variant = {
  label: string;
  html: string;
};

export type RenderResult = {
  status_code: number;
  final_url: string;
  title: string;
  html: string;
  user_agent: string;
  headers: Record<string, string>;
  cookies: ReadonlyArray<Cookie>;
  replay: Replay;
  challenge?: Challenge;
  wait_for_matched?: boolean;
  traffic?: Traffic;
  explored_urls?: string[];
  variants?: Variant[];
};
