import { useContext, useEffect, useState } from "react";
import { apiText, BatchContext, batchPath } from "../../api";

export function usePageMarkdown(pageId: string | null): string {
  const batchId = useContext(BatchContext);
  const [markdown, setMarkdown] = useState("");

  useEffect(() => {
    if (!pageId) return;
    setMarkdown("Loading");
    apiText(batchPath(batchId, `/pages/${encodeURIComponent(pageId)}/markdown`))
      .then(setMarkdown)
      .catch((err: unknown) => setMarkdown(`Failed to load: ${String(err)}`));
  }, [batchId, pageId]);

  return markdown;
}
