import { useState } from "react";
import type { Link } from "../../types";
import { LinkRow } from "./LinkRow";

export function LinksTab({ links }: { links: Link[] }) {
  const [onlyMatched, setOnlyMatched] = useState(true);
  const visible = onlyMatched ? links.filter((l) => (l.matched_page_types ?? []).length > 0 || l.selected_for_crawl) : links;

  return (
    <div>
      <label className="toggle">
        <input type="checkbox" checked={onlyMatched} onChange={(e) => setOnlyMatched(e.target.checked)} />
        Only matched or crawled links ({visible.length} of {links.length})
      </label>
      <table>
        <thead>
          <tr>
            <th>URL</th>
            <th>Anchor</th>
            <th>Region</th>
            <th>Internal</th>
            <th>Matched types</th>
            <th>Crawled</th>
            <th className="num">Seen</th>
          </tr>
        </thead>
        <tbody>
          {visible.map((l, i) => (
            <LinkRow key={`${l.url_normalized}-${i}`} link={l} />
          ))}
        </tbody>
      </table>
    </div>
  );
}
