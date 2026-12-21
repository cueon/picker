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
 * One logo per AI service, always drawn as it is. Whether that service
 * recommended the brand is told outside the logo, in a small mark under it: a
 * check on a green chip, or a cross on a grey one. The logos themselves are never
 * dimmed, struck through or recoloured, which their owners' guidelines ask for.
 * The state is also in the label, so it does not depend on colour alone.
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
            title={v.detail}
          >
            <span className="ai-logo" style={m.official ? undefined : { color: m.color }}>
              <Logo modelId={v.modelId} label={v.label} />
            </span>
            {captions && !m.official && <small>{m.caption}</small>}
            {/* ChatGPT 로고에는 이름이 들어 있어 글자 줄이 없다. 빈 줄을 두어 칩이 다른 서비스와 같은 높이에 놓이게 한다. */}
            {captions && m.official && <small className="ai-spacer" aria-hidden="true">&nbsp;</small>}
            <i className="ai-chip">{v.on ? "✓" : "✕"}</i>
          </span>
        );
      })}
    </span>
  );
}
