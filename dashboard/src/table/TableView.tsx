import type { ReactNode } from "react";
import { SiteFilters } from "../filters/SiteFilters";
import type { SiteFilterState } from "../filters/useSiteFilters";
import type { Data } from "../types";
import { AttributeTable } from "./AttributeTable";

type Props = { bar: ReactNode; data: Data; filters: SiteFilterState; open: (id: string) => void };

export function TableView({ bar, data, filters, open }: Props) {
  return (
    <div className="table-layout">
      {bar}
      <SiteFilters sites={data.sites} filters={filters} />
      <AttributeTable sites={filters.sites} attributes={data.attributes} open={open} />
    </div>
  );
}
