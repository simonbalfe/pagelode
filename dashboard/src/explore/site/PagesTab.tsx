import { useState } from "react";
import type { Page } from "../../types";
import { PageRow } from "./PageRow";
import { usePageMarkdown } from "./usePageMarkdown";

export function PagesTab({ pages }: { pages: Page[] }) {
  const [open, setOpen] = useState<string | null>(null);
  const markdown = usePageMarkdown(open);

  return (
    <table>
      <thead>
        <tr>
          <th>Type</th>
          <th>URL</th>
          <th>Method</th>
          <th className="num">HTTP</th>
          <th className="num">Words</th>
          <th className="num">ms</th>
          <th>Title / error</th>
        </tr>
      </thead>
      <tbody>
        {pages.map((p) => (
          <PageRow
            key={p.page_id}
            page={p}
            open={open === p.page_id}
            markdown={markdown}
            toggle={() => setOpen(open === p.page_id ? null : p.page_id)}
          />
        ))}
      </tbody>
    </table>
  );
}
