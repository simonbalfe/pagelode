import { useContext, useEffect, useState } from "react";
import { apiJSON, BatchContext, batchPath } from "../../api";
import type { SiteDetailData } from "../../types";

export function useSiteDetail(companyId: string): { detail: SiteDetailData | null; error: string } {
  const batchId = useContext(BatchContext);
  const [detail, setDetail] = useState<SiteDetailData | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    setDetail(null);
    setError("");
    apiJSON<SiteDetailData>(batchPath(batchId, `/sites/${encodeURIComponent(companyId)}`))
      .then(setDetail)
      .catch((err: unknown) => setError(String(err)));
  }, [batchId, companyId]);

  return { detail, error };
}
