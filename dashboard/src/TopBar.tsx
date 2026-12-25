import { BatchProgress } from "./BatchProgress";
import type { Batch, BatchProgress as Progress, View } from "./types";

type Props = {
  batches: Batch[];
  current: string;
  select: (id: string) => void;
  progress: Progress | null;
  view: View;
  toggleView: () => void;
  reload: () => void;
};

export function TopBar({ batches, current, select, progress, view, toggleView, reload }: Props) {
  return (
    <header className="bar">
      <select value={current} onChange={(e) => select(e.target.value)}>
        {batches.map((batch) => (
          <option key={batch.id} value={batch.id}>
            {batch.id} ({batch.sites} sites, {batch.status}){batch.saved ? ", Saved" : ""}
          </option>
        ))}
      </select>
      {progress && <BatchProgress progress={progress} />}
      <button type="button" className="push" onClick={toggleView}>
        {view === "table" ? "Explore" : "Table"}
      </button>
      <button type="button" onClick={reload}>
        Reload
      </button>
    </header>
  );
}
