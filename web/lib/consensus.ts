import type { Highlight } from "./api";

type Consensus = { unanimous: Highlight[]; split: Highlight[]; agreementReady: boolean };

/** A consensus card needs the matrices to be there and something worth saying. */
export function hasConsensus(r: Consensus): boolean {
  return r.agreementReady && ((r.unanimous?.length ?? 0) > 0 || (r.split?.length ?? 0) > 0);
}

/**
 * The one line that carries the card. A split pick is the more surprising
 * thing (a top pick that half of the AIs do not recommend), so it wins over a
 * unanimous one. Written without particles, because the right one depends on
 * how a name ends and names come in Hangul and Latin letters.
 */
export function hook(r: Pick<Consensus, "unanimous" | "split">): string | null {
  const s = r.split[0];
  if (s) return `${s.item} ${s.rank}위 ${s.name}: AI ${s.total}곳 중 ${s.count}곳만 추천`;
  const u = r.unanimous[0];
  if (u) return `${u.item} ${u.rank}위 ${u.name}: AI ${u.total}곳이 모두 추천`;
  return null;
}

/** The text that goes with the image when it is shared. */
export function shareText(situationName: string, r: Pick<Consensus, "unanimous" | "split">): string {
  const line = hook(r);
  return [`${situationName} 준비물, AI 합의 영수증`, line].filter(Boolean).join("\n");
}
