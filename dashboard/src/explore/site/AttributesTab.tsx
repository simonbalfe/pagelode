import { useState } from "react";
import { metaKeys } from "../../shared/metaKeys";
import { show } from "../../shared/show";
import type { Evidence, Row } from "../../types";
import { AttributeRow } from "./AttributeRow";

function hasValue(value: unknown): boolean {
  return value !== null && value !== false && show(value) !== "" && show(value) !== "[]";
}

export function AttributesTab({ row, evidence }: { row: Row | undefined; evidence: Evidence[] }) {
  const [onlySet, setOnlySet] = useState(true);
  if (!row) return <div className="empty">No detection row for this site.</div>;
  const byAttribute = new Map(evidence.map((e) => [e.attribute, e]));
  const keys = Object.keys(row).filter((key) => !metaKeys[key]);
  const visible = onlySet ? keys.filter((key) => hasValue(row[key])) : keys;

  return (
    <div>
      <label className="toggle">
        <input type="checkbox" checked={onlySet} onChange={(e) => setOnlySet(e.target.checked)} />
        Only attributes with a value ({visible.length} of {keys.length})
      </label>
      <table>
        <thead>
          <tr>
            <th>Attribute</th>
            <th>Value</th>
            <th>Confidence</th>
            <th>Method</th>
            <th>Evidence</th>
          </tr>
        </thead>
        <tbody>
          {visible.map((key) => (
            <AttributeRow key={key} name={key} value={row[key]} evidence={byAttribute.get(key)} />
          ))}
        </tbody>
      </table>
    </div>
  );
}
