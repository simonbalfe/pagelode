import { useMemo } from "react";
import { metaKeys } from "../shared/metaKeys";
import type { Row, Site } from "../types";
import { AttributeTableRow } from "./AttributeTableRow";

function booleanColumns(rows: Row[]): string[] {
  const columns: string[] = [];
  for (const row of rows) {
    for (const [key, value] of Object.entries(row)) {
      if (typeof value === "boolean" && !metaKeys[key] && !columns.includes(key)) columns.push(key);
    }
  }
  return columns;
}

type Props = { sites: Site[]; attributes: Row[]; open: (id: string) => void };

export function AttributeTable({ sites, attributes, open }: Props) {
  const byCompany = useMemo(() => new Map(attributes.map((row) => [String(row.company_id), row])), [attributes]);
  const columns = useMemo(() => booleanColumns(attributes), [attributes]);

  return (
    <div className="grid-scroll">
      <table className="grid">
        <thead>
          <tr>
            <th className="domain">Domain</th>
            <th>Status</th>
            {columns.map((column) => (
              <th key={column} className="rotated">
                <span>{column.replace(/^(has|is)_/, "").replaceAll("_", " ")}</span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {sites.map((site) => (
            <AttributeTableRow
              key={site.company_id}
              site={site}
              row={byCompany.get(site.company_id)}
              columns={columns}
              open={open}
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}
