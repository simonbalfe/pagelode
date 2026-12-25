import { countBy } from "../../shared/countBy";
import { metaKeys } from "../../shared/metaKeys";
import type { Data, Row, Site } from "../../types";
import { CountSection } from "./CountSection";
import { PhaseOneFlags } from "./PhaseOneFlags";

function errorCounts(sites: Site[]): [string, number][] {
  return countBy(
    sites.filter((s) => s.last_error),
    (s) => (s.last_error ?? "").slice(0, 100),
  );
}

function trueCounts(attributes: Row[]): (readonly [string, number])[] {
  const keys = [...new Set(attributes.flatMap((row) => Object.keys(row)))].filter((key) => !metaKeys[key]);
  return keys
    .map((key) => [key, attributes.filter((row) => row[key] === true).length] as const)
    .filter(([, count]) => count > 0)
    .sort((a, b) => b[1] - a[1]);
}

export function Overview({ data }: { data: Data }) {
  return (
    <div className="overview">
      <CountSection
        title="Status"
        counts={countBy(data.sites, (s) => s.crawl_status)}
        nameClass={(name) => `status-${name}`}
      />
      <PhaseOneFlags sites={data.sites} />
      <CountSection title="Pages by type" counts={Object.entries(data.page_type_counts).sort((a, b) => b[1] - a[1])} />
      <CountSection title="Attributes true" counts={trueCounts(data.attributes)} />
      <CountSection title="Errors" className="wide" counts={errorCounts(data.sites)} />
    </div>
  );
}
