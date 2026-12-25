import { useMemo } from "react";
import { useJSON } from "../useJSON";
import { buildHistory, type Fact, type Quality, type Run, type RuleScore, type Score, type Signal } from "./model";

export function useQuality(): { quality: Quality | null; error: string } {
  const signals = useJSON<{ signals: Signal[]; facts: Fact[] }>("/api/signals");
  const runs = useJSON<{ runs: Run[] }>("/api/audits");
  const scores = useJSON<{ scores: Score[]; rules: RuleScore[] }>("/api/scores");

  const quality = useMemo(() => {
    if (!signals.data || !runs.data || !scores.data) return null;
    return {
      signals: signals.data.signals,
      facts: signals.data.facts,
      runs: runs.data.runs,
      rules: scores.data.rules,
      history: buildHistory(runs.data.runs, scores.data.scores),
    };
  }, [signals.data, runs.data, scores.data]);

  return { quality, error: signals.error || runs.error || scores.error };
}
