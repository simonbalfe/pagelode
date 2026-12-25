import type { Client } from "pg";

const noStore = { headers: { "Cache-Control": "private, no-store" } };
const auditPath = /^\/api\/audits(?:\/([\w.-]+)(\/results)?)?$/;
const scoresPath = "/api/scores";

async function listRuns(db: Client): Promise<Response> {
  const runs = await db.query(
    "SELECT run_id, created_at, detector_version, git_commit, git_dirty, seed, random_sites, flagged_sites, state_sites, models, sites, cost_usd FROM runs ORDER BY created_at DESC",
  );
  return Response.json({ runs: runs.rows }, noStore);
}

async function allScores(db: Client): Promise<Response> {
  const [scores, rules] = await Promise.all([
    db.query(
      "SELECT run_id, attribute, route, precision, precision_low, precision_high, precision_n, recall, recall_low, recall_high, recall_n, tp, fp, fn, tn, outcomes FROM scorecards",
    ),
    db.query("SELECT run_id, attribute, rule, tp, fp FROM rule_scores ORDER BY fp DESC, tp DESC, rule COLLATE \"C\", run_id COLLATE \"C\", attribute COLLATE \"C\""),
  ]);
  return Response.json({ scores: scores.rows, rules: rules.rows }, noStore);
}

async function signalResults(db: Client, runId: string, attribute: string): Promise<Response> {
  const results = await db.query(
    "SELECT company_id, website, random, detector, rules, judges, decision_status, gold, outcomes, tp, fp, fn, tn FROM results WHERE run_id = $1 AND attribute = $2 ORDER BY website COLLATE \"C\"",
    [runId, attribute],
  );
  return Response.json({ results: results.rows }, noStore);
}

export function isAuditPath(pathname: string): boolean {
  return pathname === scoresPath || auditPath.test(pathname);
}

export async function handleAuditRequest(request: Request, db: Client): Promise<Response> {
  if (request.method !== "GET") return Response.json({ error: "Only GET is allowed." }, { status: 405 });
  const url = new URL(request.url);
  if (url.pathname === scoresPath) return allScores(db);
  const [, runId, wantsResults] = url.pathname.match(auditPath) ?? [];
  if (!runId) return listRuns(db);
  if (!wantsResults) return Response.json({ error: "Not found." }, { status: 404 });
  const attribute = url.searchParams.get("attribute");
  if (!attribute) return Response.json({ error: "attribute is required." }, { status: 400 });
  return signalResults(db, runId, attribute);
}
