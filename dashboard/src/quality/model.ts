export type Signal = {
  name: string;
  status: string;
  method_type: string | null;
  method: string | null;
  description: string | null;
  reason: string | null;
  client_note: string | null;
  next_step: string | null;
};

export type Fact = { name: string; section: string; field: string; value: string };

export type Run = {
  run_id: string;
  created_at: string;
  detector_version: string;
  git_commit: string | null;
  git_dirty: number | null;
  seed: number;
  random_sites: number;
  flagged_sites: number;
  state_sites: number;
  models: string;
  sites: number;
  cost_usd: number;
};

export type Score = {
  run_id: string;
  attribute: string;
  route: string;
  precision: number | null;
  precision_low: number | null;
  precision_high: number | null;
  precision_n: number | null;
  recall: number | null;
  recall_low: number | null;
  recall_high: number | null;
  recall_n: number | null;
  tp: number;
  fp: number;
  fn: number;
  tn: number;
  outcomes: string;
};

export type RuleScore = { run_id: string; attribute: string; rule: string; tp: number; fp: number };

export type AuditResult = {
  company_id: string;
  website: string;
  random: number;
  detector: string | null;
  rules: string | null;
  judges: string | null;
  decision_status: string;
  gold: string | null;
  outcomes: string;
  tp: number;
  fp: number;
  fn: number;
  tn: number;
};

export type RunScore = { run: Run; score: Score };

export type Quality = {
  signals: Signal[];
  facts: Fact[];
  runs: Run[];
  rules: RuleScore[];
  history: Map<string, RunScore[]>;
};

type Judge = { answer?: string; values?: unknown[]; quotes?: string[]; verified?: string[] };
export type Tone = "good" | "ok" | "bad" | "thin" | "none";
export type Bucket = "mistake" | "found" | "unresolved" | "negative";

const minScored = 10;

export const methodLabels: Record<string, string> = {
  rules: "Rules",
  vendor_match: "Vendor match",
  dns: "DNS lookup",
  rules_then_ai: "Rules, then AI",
  ai_prefilter: "Rules filter, then AI",
  ai: "AI",
  outside_lookup: "Outside lookup",
};

export const outcomeLabels: Record<string, string> = {
  correct: "Correct",
  false_positive: "False positive",
  rule_miss: "Rule missed it",
  crawl_miss: "Page not crawled",
  unanswered: "Detector gave nothing",
  judge_dispute: "Judges disagree",
  no_evidence: "No evidence",
  incomplete: "Judge call failed",
};

const mistakeOutcomes = new Set(["false_positive", "rule_miss", "crawl_miss", "unanswered"]);

export function parseJSON(text: string | null): unknown {
  return text === null ? null : JSON.parse(text);
}

export function display(value: unknown): string {
  if (value === null || value === undefined) return "null";
  if (Array.isArray(value)) return value.length ? value.map(display).join(", ") : "none";
  return String(value);
}

export function pct(value: number | null): string {
  return value === null ? "" : `${Math.round(value * 100)}%`;
}

export function tone(value: number | null, n: number | null): Tone {
  if (value === null) return "none";
  if ((n ?? 0) < minScored) return "thin";
  if (value >= 0.8) return "good";
  if (value >= 0.6) return "ok";
  return "bad";
}

export function f1(score: Score): number | null {
  const { precision, recall } = score;
  if (precision === null || recall === null) return null;
  return precision + recall === 0 ? 0 : (2 * precision * recall) / (precision + recall);
}

export function f1Samples(score: Score): number {
  return Math.min(score.precision_n ?? 0, score.recall_n ?? 0);
}

export function shortModel(model: string): string {
  return model.split("/").pop() ?? model;
}

export function modelNames(run: Run): string {
  return (parseJSON(run.models) as string[]).map(shortModel).join(", ");
}

export function runDate(run: Run): string {
  return run.created_at.slice(0, 10);
}

export function outcomesOf(result: AuditResult): string[] {
  return parseJSON(result.outcomes) as string[];
}

export function judgesOf(result: AuditResult): [string, Judge][] {
  return Object.entries((parseJSON(result.judges) ?? {}) as Record<string, Judge>);
}

export function bucketOf(result: AuditResult): Bucket {
  const outcomes = outcomesOf(result);
  if (result.fp > 0 || result.fn > 0 || outcomes.some((outcome) => mistakeOutcomes.has(outcome))) return "mistake";
  if (result.tp > 0) return "found";
  if (outcomes.some((outcome) => outcome !== "correct")) return "unresolved";
  return "negative";
}

export function buildHistory(runs: Run[], scores: Score[]): Map<string, RunScore[]> {
  const order = new Map(runs.map((run, index) => [run.run_id, index]));
  const byRun = new Map(runs.map((run) => [run.run_id, run]));
  const history = new Map<string, RunScore[]>();
  for (const score of scores) {
    const run = byRun.get(score.run_id);
    if (!run) continue;
    const list = history.get(score.attribute) ?? [];
    list.push({ run, score });
    history.set(score.attribute, list);
  }
  for (const list of history.values()) list.sort((a, b) => (order.get(a.run.run_id) ?? 0) - (order.get(b.run.run_id) ?? 0));
  return history;
}
