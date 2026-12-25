export function Flag({ value }: { value: boolean | null | undefined }) {
  if (value === null || value === undefined) return <span className="muted">-</span>;
  return <span className={value ? "yes" : "no"}>{value ? "yes" : "no"}</span>;
}
