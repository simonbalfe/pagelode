import type { ReactNode } from "react";
import { type Quality, type Run, type Score, modelNames, runDate } from "../quality/model";
import { Rate } from "../quality/Rate";
import { RouteLink, useNavigate } from "../route";

function scoresOf(quality: Quality, runId: string): Score[] {
  return [...quality.history.values()].flatMap((list) => list.filter((entry) => entry.run.run_id === runId).map((entry) => entry.score));
}

function Commit({ run }: { run: Run }) {
  if (!run.git_commit) return <span className="muted">not recorded</span>;
  return (
    <>
      <code>{run.git_commit.slice(0, 7)}</code>
      {run.git_dirty ? <small>uncommitted changes</small> : null}
    </>
  );
}

function RunList({ quality }: { quality: Quality }) {
  const navigate = useNavigate();
  return (
    <main className="page">
      <table className="list-table">
        <thead>
          <tr>
            <th>Run</th>
            <th>Detector</th>
            <th>Commit</th>
            <th>Judges</th>
            <th className="num">Sites</th>
            <th className="num">Signals</th>
            <th className="num">Cost</th>
          </tr>
        </thead>
        <tbody>
          {quality.runs.map((run) => (
            <tr key={run.run_id} className="row" onClick={() => navigate({ section: "accuracy", view: "runs", run: run.run_id })}>
              <td className="nowrap">
                <RouteLink to={{ section: "accuracy", view: "runs", run: run.run_id }}>{run.run_id}</RouteLink>
                <small>{runDate(run)}</small>
              </td>
              <td>
                <code>{run.detector_version}</code>
              </td>
              <td className="nowrap">
                <Commit run={run} />
              </td>
              <td>{modelNames(run)}</td>
              <td className="num">{run.sites}</td>
              <td className="num">{scoresOf(quality, run.run_id).length}</td>
              <td className="num">${run.cost_usd.toFixed(2)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </main>
  );
}

function RunDetail({ quality, run }: { quality: Quality; run: Run }) {
  const navigate = useNavigate();
  const scores = scoresOf(quality, run.run_id).sort(
    (a, b) => (a.precision ?? 2) - (b.precision ?? 2) || a.attribute.localeCompare(b.attribute),
  );
  const facts: [string, ReactNode][] = [
    ["Date", run.created_at.replace("T", " ").replace("Z", " UTC")],
    ["Detector", <code key="detector">{run.detector_version}</code>],
    ["Commit", <Commit key="commit" run={run} />],
    ["Judges", modelNames(run)],
    ["Sample", `${run.sites} sites: ${run.random_sites} random, up to ${run.flagged_sites} flagged per signal, ${run.state_sites} state checks`],
    ["Seed", run.seed],
    ["Cost", `$${run.cost_usd.toFixed(2)}`],
  ];

  return (
    <main className="page detail-page">
      <RouteLink to={{ section: "accuracy", view: "runs" }} className="back">
        Runs
      </RouteLink>
      <header className="title">
        <h1>{run.run_id}</h1>
      </header>
      <dl className="facts">
        {facts.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      <section>
        <h2>Scorecard</h2>
        <table className="compact">
          <thead>
            <tr>
              <th>Signal</th>
              <th>Precision</th>
              <th>Recall</th>
              <th className="num">Found</th>
              <th className="num">False positive</th>
              <th className="num">Missed</th>
            </tr>
          </thead>
          <tbody>
            {scores.map((score) => (
              <tr key={score.attribute} className="row" onClick={() => navigate({ section: "accuracy", view: "signals", signal: score.attribute, run: run.run_id })}>
                <td>
                  <code>{score.attribute}</code>
                </td>
                <td>
                  <Rate value={score.precision} n={score.precision_n} />
                </td>
                <td>
                  <Rate value={score.recall} n={score.recall_n} />
                </td>
                <td className="num">{score.tp}</td>
                <td className="num">{score.fp}</td>
                <td className="num">{score.fn}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </main>
  );
}

export function RunsView({ quality, runId }: { quality: Quality; runId: string | undefined }) {
  if (!runId) return <RunList quality={quality} />;
  const run = quality.runs.find((candidate) => candidate.run_id === runId);
  if (!run) return <div className="empty">Unknown run {runId}</div>;
  return <RunDetail quality={quality} run={run} />;
}
