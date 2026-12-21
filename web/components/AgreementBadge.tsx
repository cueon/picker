import type { AI, Agreement } from "@/lib/api";
import { agreementLevel, agreementText, dots, ratio } from "@/lib/agreement";
import { AiMarks } from "./AiMarks";

/** How many of the AI services recommend a brand, with one logo per service. */
export function AgreementBadge({ ais, agreement, compact = false }: { ais: AI[]; agreement: Agreement; compact?: boolean }) {
  return (
    <div className={`agree ${agreementLevel(agreement)}${compact ? " compact" : ""}`}>
      <AiMarks verdicts={dots(ais, agreement)} />
      <span className="agree-text">{compact ? ratio(agreement) : agreementText(agreement)}</span>
    </div>
  );
}
