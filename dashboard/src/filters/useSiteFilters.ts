import { useMemo, useState } from "react";
import type { Data, Site } from "../types";

export type SiteFilterState = {
  status: string;
  setStatus: (status: string) => void;
  query: string;
  setQuery: (query: string) => void;
  sites: Site[];
};

export function useSiteFilters(data: Data | null): SiteFilterState {
  const [status, setStatus] = useState("all");
  const [query, setQuery] = useState("");

  const sites = useMemo(() => {
    if (!data) return [];
    const q = query.trim().toLowerCase();
    return data.sites.filter(
      (site) => (status === "all" || site.crawl_status === status) && (q === "" || site.website.toLowerCase().includes(q)),
    );
  }, [data, status, query]);

  return { status, setStatus, query, setQuery, sites };
}
