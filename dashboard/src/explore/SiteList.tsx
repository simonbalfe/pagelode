import type { Site } from "../types";

type Props = { sites: Site[]; selected: string | null; select: (id: string) => void };

export function SiteList({ sites, selected, select }: Props) {
  return (
    <table>
      <thead>
        <tr>
          <th>Domain</th>
          <th>Status</th>
          <th className="num">HTTP</th>
          <th className="num">Pages</th>
        </tr>
      </thead>
      <tbody>
        {sites.map((s) => (
          <tr key={s.company_id} className={s.company_id === selected ? "selected" : ""} onClick={() => select(s.company_id)}>
            <td>{s.website}</td>
            <td className={`status-${s.crawl_status}`}>{s.crawl_status}</td>
            <td className="num">{s.http_status ?? ""}</td>
            <td className="num">
              {s.pages_crawled}/{s.pages_found}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
