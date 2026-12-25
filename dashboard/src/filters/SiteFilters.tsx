import { countBy } from "../shared/countBy";
import type { Site } from "../types";
import type { SiteFilterState } from "./useSiteFilters";

export function SiteFilters({ sites, filters }: { sites: Site[]; filters: SiteFilterState }) {
  const statuses = countBy(sites, (site) => site.crawl_status);

  return (
    <div className="filters">
      <input placeholder="Filter domains" value={filters.query} onChange={(e) => filters.setQuery(e.target.value)} />
      <select value={filters.status} onChange={(e) => filters.setStatus(e.target.value)}>
        <option value="all">All statuses ({sites.length})</option>
        {statuses.map(([name, count]) => (
          <option key={name} value={name}>
            {name} ({count})
          </option>
        ))}
      </select>
    </div>
  );
}
