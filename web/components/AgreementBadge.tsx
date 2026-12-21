import type { AI, Agreement } from "@/lib/api";
import { agreementLevel, agreementText, dots } from "@/lib/agreement";

/** How many of the AI services recommend a brand, with one dot per service. */
export function AgreementBadge({ ais, agreement }: { ais: AI[]; agreement: Agreement }) {
  const all = dots(ais, agreement);
  return (
    <div className={`agree ${agreementLevel(agreement)}`}>
      <span className="agree-dots" role="img" aria-label={all.map((d) => d.detail).join(", ")}>
        {all.map((d) => (
          <i key={d.label} className={d.on ? "on" : ""} title={d.detail} />
        ))}
      </span>
      <span className="agree-text">{agreementText(agreement)}</span>
    </div>
  );
}
