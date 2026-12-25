import { useContext, useEffect, useState } from "react";
import { apiJSON, BatchContext, batchPath } from "../../api";
import type { Link } from "../../types";

export function useSiteLinks(companyId: string): { links: Link[] | null; error: string } {
  const batchId = useContext(BatchContext);
  const [links, setLinks] = useState<Link[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    setLinks(null);
    setError("");
    apiJSON<{ links: Link[] }>(batchPath(batchId, `/sites/${encodeURIComponent(companyId)}/links`))
      .then((body) => setLinks(body.links))
      .catch((err: unknown) => setError(String(err)));
  }, [batchId, companyId]);

  return { links, error };
}
