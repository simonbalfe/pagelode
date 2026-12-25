import type { ReactNode } from "react";
import { SiteFilters } from "../filters/SiteFilters";
import type { SiteFilterState } from "../filters/useSiteFilters";
import type { Data } from "../types";
import { Overview } from "./overview/Overview";
import { SiteDetail } from "./site/SiteDetail";
import type { Tab } from "./site/tabs";
import { SiteList } from "./SiteList";

type Props = {
  bar: ReactNode;
  data: Data;
  filters: SiteFilterState;
  selected: string | null;
  select: (id: string) => void;
  tab: Tab;
  setTab: (tab: Tab) => void;
};

export function ExploreView({ bar, data, filters, selected, select, tab, setTab }: Props) {
  const site = data.sites.find((s) => s.company_id === selected) ?? null;

  return (
    <div className="layout">
      {bar}

      <aside className="list">
        <SiteFilters sites={data.sites} filters={filters} />
        <SiteList sites={filters.sites} selected={selected} select={select} />
      </aside>

      <main className="detail">
        {site ? <SiteDetail data={data} site={site} tab={tab} setTab={setTab} /> : <Overview data={data} />}
      </main>
    </div>
  );
}
