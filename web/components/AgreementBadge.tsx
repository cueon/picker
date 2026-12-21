import type { AI, Agreement } from "@/lib/api";
import { agreementLevel, agreementText, dots, ratio } from "@/lib/agreement";

/** How many of the AI services recommend a brand, with one dot per service. */
export function AgreementBadge({ ais, agreement, compact = false }: { ais: AI[]; agreement: Agreement; compact?: boolean }) {
  const all = dots(ais, agreement);
  return (
    <div className={`agree ${agreementLevel(agreement)}${compact ? " compact" : ""}`}>
      <span className="agree-dots" role="img" aria-label={all.map((d) => d.detail).join(", ")}>
        {all.map((d) => (
          <i key={d.label} className={d.on ? "on" : ""} title={d.detail} />
        ))}
      </span>
      <span className="agree-text">{compact ? ratio(agreement) : agreementText(agreement)}</span>
    </div>
  );
}
