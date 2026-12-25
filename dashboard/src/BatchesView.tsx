import { useState } from "react";
import { BatchContext } from "./api";
import { ExploreView } from "./explore/ExploreView";
import type { Tab } from "./explore/site/tabs";
import { useSiteFilters } from "./filters/useSiteFilters";
import { TableView } from "./table/TableView";
import { TopBar } from "./TopBar";
import type { View } from "./types";
import { useBatches } from "./useBatches";
import { useCrawlData } from "./useCrawlData";

export function BatchesView() {
  const { batches, current, select, error: batchError } = useBatches();
  const { data, progress, error, load } = useCrawlData(current);
  const filters = useSiteFilters(data);
  const [selected, setSelected] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("attributes");
  const [view, setView] = useState<View>("table");

  if (batchError) return <div className="empty">Failed to load batches: {batchError}</div>;
  if (!batches) return <div className="empty">Loading</div>;
  if (!current) return <div className="empty">No batches</div>;
  if (error) return <div className="empty">Failed to load: {error}</div>;
  if (!data) return <div className="empty">Loading</div>;

  const bar = (
    <TopBar
      batches={batches}
      current={current}
      select={select}
      progress={progress}
      view={view}
      toggleView={() => setView(view === "table" ? "explore" : "table")}
      reload={load}
    />
  );

  const openSite = (id: string) => {
    setSelected(id);
    setView("explore");
  };

  return (
    <BatchContext.Provider value={current}>
      {view === "table" ? (
        <TableView bar={bar} data={data} filters={filters} open={openSite} />
      ) : (
        <ExploreView
          bar={bar}
          data={data}
          filters={filters}
          selected={selected}
          select={setSelected}
          tab={tab}
          setTab={setTab}
        />
      )}
    </BatchContext.Provider>
  );
}
