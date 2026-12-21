import type { AI, Agreement } from "./api";

/** "AI 6곳 중 5곳이 추천" */
export function agreementText(a: Agreement): string {
  return `AI ${a.total}곳 중 ${a.count}곳이 추천`;
}

/** How agreed a brand is, for the colour of its badge: everyone, most, or only some. */
export function agreementLevel(a: Agreement): "all" | "most" | "some" {
  if (a.total > 0 && a.count === a.total) return "all";
  return a.count * 2 > a.total ? "most" : "some";
}

export type Dot = { modelId: string; label: string; on: boolean; detail: string };

/** One entry per AI service, in the order the page lists them, with the numbers behind it for a tooltip. */
export function dots(ais: AI[], a: Agreement): Dot[] {
  return ais.map((ai, i) => {
    const cell = a.cells[i];
    const mentions = cell?.mentions ?? 0;
    const trials = cell?.trials ?? 0;
    return {
      modelId: ai.modelId,
      label: ai.label,
      on: mentions > 0,
      detail: mentions > 0 ? `${ai.label}: 답변 ${trials}개 중 ${mentions}개에서 추천` : `${ai.label}: 추천하지 않았어요`,
    };
  });
}

/** "6/6" for a compact chip on a pick. */
export function ratio(a: Agreement): string {
  return `${a.count}/${a.total}`;
}

/** One line for a highlighted pick: "청소기: 로보락, AI 6곳 모두 추천". */
export function highlightText(h: { item: string; name: string; count: number; total: number }): string {
  const who = h.count === h.total ? `AI ${h.total}곳 모두 추천` : `AI ${h.total}곳 중 ${h.count}곳만 추천`;
  return `${h.item}: ${h.name}, ${who}`;
}

/** The same verdicts for a highlight, which carries the cells without the Agreement wrapper. */
export function verdictsOf(ais: AI[], cells: { trials: number; mentions: number }[]): Dot[] {
  return ais.map((ai, i) => {
    const on = (cells[i]?.mentions ?? 0) > 0;
    return { modelId: ai.modelId, label: ai.label, on, detail: `${ai.label}: ${on ? "추천했어요" : "추천하지 않았어요"}` };
  });
}
