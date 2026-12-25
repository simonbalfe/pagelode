import { useState } from "react";
import { type Quality, type RunScore, type Signal, type Tone, f1, f1Samples, methodLabels, runDate, tone } from "../quality/model";
import { Rate } from "../quality/Rate";
import { RouteLink, useNavigate } from "../route";
import { InlineCode } from "./InlineCode";

const toneOrder: Tone[] = ["bad", "ok", "good", "thin", "none"];
const toneLabels: Record<Tone, string> = {
  bad: "Under 60%",
  ok: "60-80%",
  good: "80%+",
  thin: "Under 10 samples",
  none: "Not scored",
};

type Row = { signal: Signal; latest: RunScore | undefined; runs: number; f1: number | null; tone: Tone };

function rowsOf(quality: Quality): Row[] {
  return quality.signals.map((signal) => {
    const history = quality.history.get(signal.name) ?? [];
    const latest = history[0];
    const score = latest ? f1(latest.score) : null;
    return {
      signal,
      latest,
      runs: history.length,
      f1: score,
      tone: !latest ? "none" : score === null ? "thin" : tone(score, f1Samples(latest.score)),
    };
  });
}

function compareRows(a: Row, b: Row): number {
  return (
    toneOrder.indexOf(a.tone) - toneOrder.indexOf(b.tone) ||
    (a.f1 ?? 1) - (b.f1 ?? 1) ||
    a.signal.name.localeCompare(b.signal.name)
  );
}

type SortKey = "signal" | "method" | "f1" | "precision" | "recall" | "audit";
type Sort = { key: SortKey; desc: boolean } | null;

const columns: { key: SortKey; label: string }[] = [
  { key: "signal", label: "Signal" },
  { key: "method", label: "Method" },
  { key: "f1", label: "F1" },
  { key: "precision", label: "Precision" },
  { key: "recall", label: "Recall" },
  { key: "audit", label: "Last audit" },
];

function sortValue(row: Row, key: SortKey): string | number | null {
  const score = row.latest?.score;
  switch (key) {
    case "signal":
      return row.signal.name;
    case "method":
      return row.signal.method_type ? (methodLabels[row.signal.method_type] ?? row.signal.method_type) : null;
    case "f1":
      return row.f1;
    case "precision":
      return score?.precision ?? null;
    case "recall":
      return score?.recall ?? null;
    case "audit":
      return row.latest?.run.created_at ?? null;
  }
}

function compareBy(sort: Sort): (a: Row, b: Row) => number {
  if (!sort) return compareRows;
  return (a, b) => {
    const left = sortValue(a, sort.key);
    const right = sortValue(b, sort.key);
    if (left === null || right === null) return left === right ? compareRows(a, b) : left === null ? 1 : -1;
    const order = typeof left === "number" && typeof right === "number" ? left - right : String(left).localeCompare(String(right));
    return (sort.desc ? -order : order) || compareRows(a, b);
  };
}

function matches(row: Row, query: string): boolean {
  if (!query) return true;
  const { name, description, method } = row.signal;
  return [name, description, method].join(" ").toLowerCase().includes(query);
}

function Drift({ signals }: { signals: Signal[] }) {
  const inCode = new Set(__DETECTOR__.signals);
  const collecting = new Set(signals.filter((signal) => signal.status === "collecting").map((signal) => signal.name));
  const missing = [...inCode].filter((name) => !collecting.has(name));
  const extra = [...collecting].filter((name) => !inCode.has(name));
  if (missing.length === 0 && extra.length === 0) return null;
  const list = (names: string[]) => names.map((name) => `\`${name}\``).join(", ");
  return (
    <p className="drift">
      {missing.length > 0 && <InlineCode text={`In code, not collecting in the database: ${list(missing)}. `} />}
      {extra.length > 0 && <InlineCode text={`Collecting in the database, not in code: ${list(extra)}.`} />}
    </p>
  );
}

function SignalRow({ row }: { row: Row }) {
  const navigate = useNavigate();
  const { signal, latest } = row;
  return (
    <tr className="row" onClick={() => navigate({ section: "accuracy", view: "signals", signal: signal.name })}>
      <td>
        <RouteLink to={{ section: "accuracy", view: "signals", signal: signal.name }}>
          <code>{signal.name}</code>
        </RouteLink>
        {signal.status !== "collecting" && <span className="tag">{signal.status}</span>}
        <small>{signal.description}</small>
      </td>
      <td>{signal.method_type && <span className="tag">{methodLabels[signal.method_type] ?? signal.method_type}</span>}</td>
      <td>{latest && <Rate value={row.f1} n={f1Samples(latest.score)} />}</td>
      <td>{latest && <Rate value={latest.score.precision} n={latest.score.precision_n} />}</td>
      <td>{latest && <Rate value={latest.score.recall} n={latest.score.recall_n} />}</td>
      <td className="nowrap">
        {latest ? runDate(latest.run) : <span className="muted">never</span>}
        {row.runs > 1 && <small>{row.runs} runs</small>}
      </td>
    </tr>
  );
}

export function SignalsView({ quality }: { quality: Quality }) {
  const [query, setQuery] = useState("");
  const [everything, setEverything] = useState(false);
  const [only, setOnly] = useState<Tone | null>(null);
  const [sort, setSort] = useState<Sort>(null);
  const toggleSort = (key: SortKey) =>
    setSort((current) => (current?.key !== key ? { key, desc: false } : current.desc ? null : { key, desc: true }));

  const scope = rowsOf(quality).filter((row) => everything || row.signal.status === "collecting");
  const shown = scope.filter((row) => (!only || row.tone === only) && matches(row, query.trim().toLowerCase())).sort(compareBy(sort));

  return (
    <main className="page">
      <div className="toolbar">
        <input type="search" placeholder="Search" value={query} onChange={(e) => setQuery(e.target.value)} />
        <div className="segments">
          <button type="button" className={only === null ? "on" : ""} onClick={() => setOnly(null)}>
            All {scope.length}
          </button>
          {toneOrder.map((key) => {
            const total = scope.filter((row) => row.tone === key).length;
            if (total === 0) return null;
            return (
              <button key={key} type="button" className={only === key ? "on" : ""} onClick={() => setOnly(only === key ? null : key)}>
                <span className={`dot ${key}`} />
                {toneLabels[key]} {total}
              </button>
            );
          })}
        </div>
        <label className="check">
          <input type="checkbox" checked={everything} onChange={(e) => setEverything(e.target.checked)} />
          Not collecting
        </label>
      </div>
      <Drift signals={quality.signals} />
      <table className="list-table">
        <thead>
          <tr>
            {columns.map((column) => (
              <th key={column.key} aria-sort={sort?.key === column.key ? (sort.desc ? "descending" : "ascending") : "none"}>
                <button type="button" className="sort" onClick={() => toggleSort(column.key)}>
                  {column.label}
                  {sort?.key === column.key && <span>{sort.desc ? " ▼" : " ▲"}</span>}
                </button>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {shown.map((row) => (
            <SignalRow key={row.signal.name} row={row} />
          ))}
        </tbody>
      </table>
    </main>
  );
}
