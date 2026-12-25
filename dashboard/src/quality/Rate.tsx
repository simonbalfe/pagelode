import { pct, tone } from "./model";

type Props = { value: number | null; low?: number | null; high?: number | null; n: number | null; range?: boolean };

export function Rate({ value, low = null, high = null, n, range = false }: Props) {
  if (value === null) return <span className="muted">n/a</span>;
  return (
    <span className="rate">
      <span className={`pill ${tone(value, n)}`}>{pct(value)}</span>
      <small>
        {range && low !== null && high !== null ? `${pct(low)} to ${pct(high)}, ` : ""}n={n ?? 0}
      </small>
    </span>
  );
}
