import { Flag } from "../shared/Flag";
import type { Row, Site } from "../types";

type Props = { site: Site; row: Row | undefined; columns: string[]; open: (id: string) => void };

export function AttributeTableRow({ site, row, columns, open }: Props) {
  return (
    <tr onClick={() => open(site.company_id)}>
      <td className="domain">{site.website}</td>
      <td className={`status-${site.crawl_status}`}>{site.crawl_status}</td>
      {columns.map((column) => (
        <td key={column} className="cell">
          <Flag value={row?.[column] as boolean | null | undefined} />
        </td>
      ))}
    </tr>
  );
}
