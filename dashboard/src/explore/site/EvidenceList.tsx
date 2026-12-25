import type { Proof } from "../../types";

function foundAt(proof: Proof): string {
  const place = [proof.region, proof.source_page_type].filter(Boolean).join(" of ");
  const page = proof.source_url ? ` (${proof.source_url})` : "";
  return place || page ? `found in ${place || "page"}${page}` : "";
}

function ProofItem({ proof }: { proof: Proof }) {
  const where = foundAt(proof);
  return (
    <div className="proof">
      {proof.rule && (
        <span className="rule">
          <code>{proof.rule}</code>
          {proof.matched && (
            <>
              {" matched "}
              <q>{proof.matched}</q>
            </>
          )}
        </span>
      )}
      {proof.url && (
        <a href={proof.url} target="_blank" rel="noreferrer">
          {proof.url}
        </a>
      )}
      {where && <span className="snippet">{where}</span>}
      {proof.snippet && <span className="snippet">{proof.snippet}</span>}
    </div>
  );
}

export function EvidenceList({ proofs }: { proofs: Proof[] }) {
  return proofs.map((proof, i) => <ProofItem key={i} proof={proof} />);
}
