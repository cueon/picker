import { markOf } from "@/lib/aiMark";

import type { Dot as Verdict } from "@/lib/agreement";

function Logo({ modelId, label }: { modelId: string; label: string }) {
  const m = markOf(modelId, label);
  if (m.path) {
    return (
      <svg viewBox="0 0 24 24" width="100%" height="100%" aria-hidden="true" focusable="false">
        <path d={m.path} fill="currentColor" />
      </svg>
    );
  }
  return <b className="ai-glyph">GPT</b>;
}

/**
 * One logo per AI service. A lit logo means that service recommended the brand;
 * a grey, struck-through one means it did not. The state is also in the label,
 * so it does not depend on colour alone.
 */
export function AiMarks({ verdicts, captions = true }: { verdicts: Verdict[]; captions?: boolean }) {
  return (
    <span className="ai-marks" role="img" aria-label={verdicts.map((v) => v.detail).join(", ")}>
      {verdicts.map((v) => {
        const m = markOf(v.modelId, v.label);
        return (
          <span
            key={v.modelId}
            className={`ai-mark ${v.on ? "on" : "off"}`}
            style={v.on ? { color: m.color } : undefined}
            title={v.detail}
          >
            <span className="ai-logo">
              <Logo modelId={v.modelId} label={v.label} />
            </span>
            {captions && <small>{m.caption}</small>}
          </span>
        );
      })}
    </span>
  );
}
