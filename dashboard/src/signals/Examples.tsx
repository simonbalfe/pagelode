import { useState } from "react";
import { type AuditResult, type Bucket, bucketOf, display, judgesOf, outcomeLabels, outcomesOf, parseJSON, type Run, shortModel } from "../quality/model";
import { useJSON } from "../useJSON";

const previewSize = 6;
const groups: { bucket: Bucket; title: string }[] = [
  { bucket: "mistake", title: "Mistakes" },
  { bucket: "found", title: "Correct finds" },
  { bucket: "unresolved", title: "Unscored" },
];

function siteURL(website: string): string {
  return `https://${website.replace(/^https?:\/\//, "")}`;
}

function agreedAnswer(result: AuditResult): string {
  if (result.decision_status !== "agreed") return outcomeLabels[result.decision_status] ?? result.decision_status;
  const gold = parseJSON(result.gold);
  if (Array.isArray(gold) && gold.length === 0) return isFlag(parseJSON(result.detector)) ? "false" : "none";
  return display(gold);
}

function isFlag(value: unknown): boolean {
  return typeof value === "boolean" || value === "true" || value === "false";
}

function Example({ result }: { result: AuditResult }) {
  const rules = (parseJSON(result.rules) ?? []) as string[];
  const outcomes = outcomesOf(result).filter((outcome) => outcome !== "correct");
  return (
    <article className="example">
      <header>
        <a href={siteURL(result.website)} target="_blank" rel="noreferrer">
          {result.website}
        </a>
        <span className="tag">{result.random ? "random sample" : "flagged sample"}</span>
        {outcomes.map((outcome) => (
          <span key={outcome} className={`tag ${outcome}`}>
            {outcomeLabels[outcome] ?? outcome}
          </span>
        ))}
      </header>
      <dl>
        <dt>Detector</dt>
        <dd>
          {display(parseJSON(result.detector))}
          {rules.map((rule) => (
            <code key={rule} className="rule-name">
              {rule}
            </code>
          ))}
        </dd>
        <dt>Judges agreed</dt>
        <dd>{agreedAnswer(result)}</dd>
        {judgesOf(result).map(([model, judge]) => {
          const quotes = judge.verified?.length ? judge.verified : (judge.quotes ?? []);
          return (
            <div key={model} className="judge">
              <dt>{shortModel(model)}</dt>
              <dd>
                {judge.answer ?? "no answer"}
                {judge.values?.length ? `: ${display(judge.values)}` : ""}
                {quotes.slice(0, 2).map((quote) => (
                  <q key={quote}>{quote}</q>
                ))}
              </dd>
            </div>
          );
        })}
      </dl>
    </article>
  );
}

function Group({ title, results }: { title: string; results: AuditResult[] }) {
  const [all, setAll] = useState(false);
  if (results.length === 0) return null;
  const shown = all ? results : results.slice(0, previewSize);
  return (
    <div className="example-group">
      <h3>
        {title} <span className="muted">{results.length}</span>
      </h3>
      <div className="examples">
        {shown.map((result) => (
          <Example key={result.company_id} result={result} />
        ))}
      </div>
      {results.length > previewSize && (
        <button type="button" onClick={() => setAll(!all)}>
          {all ? "Show fewer" : `Show all ${results.length}`}
        </button>
      )}
    </div>
  );
}

export function Examples({ run, attribute }: { run: Run; attribute: string }) {
  const params = new URLSearchParams({ attribute });
  const { data, error } = useJSON<{ results: AuditResult[] }>(`/api/audits/${encodeURIComponent(run.run_id)}/results?${params}`);

  return (
    <section>
      <h2>
        Example sites <span className="muted">{run.run_id}</span>
      </h2>
      {error && <p className="error">{error}</p>}
      {!data && !error && <p className="muted">Loading</p>}
      {data && (
        <>
          {groups.map(({ bucket, title }) => (
            <Group key={bucket} title={title} results={data.results.filter((result) => bucketOf(result) === bucket)} />
          ))}
          <p className="muted">Correctly empty: {data.results.filter((result) => bucketOf(result) === "negative").length} sites</p>
        </>
      )}
    </section>
  );
}
