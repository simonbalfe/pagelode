import { Flag } from "../../shared/Flag";
import { show } from "../../shared/show";
import type { Evidence } from "../../types";
import { EvidenceList } from "./EvidenceList";

type Props = { name: string; value: unknown; evidence: Evidence | undefined };

export function AttributeRow({ name, value, evidence }: Props) {
  return (
    <tr>
      <td>{name}</td>
      <td className="value">{typeof value === "boolean" || value === null ? <Flag value={value} /> : show(value)}</td>
      <td>{evidence?.confidence}</td>
      <td>{evidence?.method}</td>
      <td className="evidence">
        <EvidenceList proofs={evidence?.evidence ?? []} />
        {evidence?.null_reason && <span className="snippet">null: {evidence.null_reason}</span>}
      </td>
    </tr>
  );
}
