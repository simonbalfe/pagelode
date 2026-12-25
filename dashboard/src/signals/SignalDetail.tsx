import { type Fact, type Quality, type RunScore, type Signal, methodLabels, modelNames, runDate } from "../quality/model";
import { Rate } from "../quality/Rate";
import { RouteLink, useNavigate } from "../route";
import { Examples } from "./Examples";
import { InlineCode } from "./InlineCode";

function Method({ signal, quality, runId }: { signal: Signal; quality: Quality; runId: string | undefined }) {
  const rules = quality.rules.filter((rule) => rule.attribute === signal.name && rule.run_id === runId);
  return (
    <section>
      <h2>How we get it</h2>
      {signal.method_type && <span className="tag">{methodLabels[signal.method_type] ?? signal.method_type}</span>}
      <p className="method">
        <InlineCode text={signal.method ?? "No method recorded."} />
      </p>
      {rules.length > 0 && (
        <table className="compact">
          <thead>
            <tr>
              <th>Rule that fired</th>
              <th className="num">Correct</th>
              <th className="num">False positive</th>
            </tr>
          </thead>
          <tbody>
            {rules.map((rule) => (
              <tr key={rule.rule}>
                <td>
                  <code>{rule.rule}</code>
                </td>
                <td className="num">{rule.tp}</td>
                <td className={rule.fp > 0 ? "num error" : "num"}>{rule.fp}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

function RunHistory({ name, history, runId }: { name: string; history: RunScore[]; runId: string | undefined }) {
  const navigate = useNavigate();
  return (
    <section>
      <h2>Accuracy by audit run</h2>
      {history.length === 0 ? (
        <p className="muted">Never audited.</p>
      ) : (
        <table className="compact">
          <thead>
            <tr>
              <th>Run</th>
              <th>Judges</th>
              <th>Precision</th>
              <th>Recall</th>
              <th className="num">Found</th>
              <th className="num">False positive</th>
              <th className="num">Missed</th>
            </tr>
          </thead>
          <tbody>
            {history.map(({ run, score }) => (
              <tr
                key={run.run_id}
                className={run.run_id === runId ? "row selected" : "row"}
                onClick={() => navigate({ section: "accuracy", view: "signals", signal: name, run: run.run_id })}
              >
                <td className="nowrap">
                  {runDate(run)}
                  <small>{run.run_id}</small>
                </td>
                <td>{modelNames(run)}</td>
                <td>
                  <Rate value={score.precision} low={score.precision_low} high={score.precision_high} n={score.precision_n} range />
                </td>
                <td>
                  <Rate value={score.recall} low={score.recall_low} high={score.recall_high} n={score.recall_n} range />
                </td>
                <td className="num">{score.tp}</td>
                <td className="num">{score.fp}</td>
                <td className="num">{score.fn}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

function Notes({ signal, facts }: { signal: Signal; facts: Fact[] }) {
  const items: [string, string][] = [
    ["Why", signal.reason ?? ""],
    ["Tom", signal.client_note ?? ""],
    ["Next step", signal.next_step ?? ""],
    ...facts.map((fact): [string, string] => [`${fact.section}: ${fact.field}`, fact.value]),
  ];
  const filled = items.filter(([, value]) => value);
  if (filled.length === 0) return null;
  return (
    <details className="notes">
      <summary>Notes</summary>
      <dl>
        {filled.map(([field, value], index) => (
          <div key={`${field}-${index}`}>
            <dt>{field}</dt>
            <dd>
              <InlineCode text={value} />
            </dd>
          </div>
        ))}
      </dl>
    </details>
  );
}

export function SignalDetail({ quality, name, runId }: { quality: Quality; name: string; runId: string | undefined }) {
  const signal = quality.signals.find((candidate) => candidate.name === name);
  if (!signal) return <div className="empty">Unknown signal {name}</div>;
  const history = quality.history.get(name) ?? [];
  const selected = history.find((entry) => entry.run.run_id === runId) ?? history[0];

  return (
    <main className="page detail-page">
      <RouteLink to={{ section: "accuracy", view: "signals" }} className="back">
        Signals
      </RouteLink>
      <header className="title">
        <h1>
          <code>{signal.name}</code>
          {signal.status !== "collecting" && <span className="tag">{signal.status}</span>}
        </h1>
        {signal.description && <p className="muted">{signal.description}</p>}
      </header>
      <Method signal={signal} quality={quality} runId={selected?.run.run_id} />
      <RunHistory name={name} history={history} runId={selected?.run.run_id} />
      {selected && <Examples key={selected.run.run_id} run={selected.run} attribute={name} />}
      <Notes signal={signal} facts={quality.facts.filter((fact) => fact.name === name)} />
    </main>
  );
}
