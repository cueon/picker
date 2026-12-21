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
  if (m.official === "chatgpt") {
    // Two files, one shown at a time by the theme: the black and the white lockup, as provided.
    return (
      <>
        <img className="oai-black" src="/brand/OAI_ChatGPT_Lockup_Black.svg" alt="" />
        <img className="oai-white" src="/brand/OAI_ChatGPT_Lockup_White.svg" alt="" />
      </>
    );
  }
  return <b className="ai-glyph">{m.caption.slice(0, 3)}</b>;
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
            className={`ai-mark ${v.on ? "on" : "off"}${m.official ? " official" : ""}`}
            style={v.on ? { color: m.color } : undefined}
            title={v.detail}
          >
            <span className="ai-logo">
              <Logo modelId={v.modelId} label={v.label} />
            </span>
            {captions && (m.official ? <small className="ai-badge">{v.on ? "✓ 추천" : "✕ 추천 안 함"}</small> : <small>{m.caption}</small>)}
          </span>
        );
      })}
    </span>
  );
}
