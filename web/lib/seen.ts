// 지난번에 본 체크리스트의 항목별 1위. 이 브라우저에만 저장하고, 다시 열었을 때 바뀐 1위를 알려 준다.
const PREFIX = "picker-seen:";

export type Seen = { week: string; tops: Record<string, string> };

export type Turnover = { item: string; from: string; to: string };

export function loadSeen(id: string): Seen | null {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(PREFIX + id) ?? "null");
    if (v && typeof v === "object" && typeof (v as Seen).week === "string" && typeof (v as Seen).tops === "object") return v as Seen;
  } catch {
    // 저장소를 못 읽으면 처음 보는 것으로 친다.
  }
  return null;
}

export function saveSeen(id: string, seen: Seen): void {
  try {
    localStorage.setItem(PREFIX + id, JSON.stringify(seen));
  } catch {
    // 저장하지 못해도 화면은 그대로 동작한다.
  }
}

// 지난번과 주가 다를 때만, 1위 브랜드가 바뀐 항목을 알려 준다. 같은 주에는 아무것도 알리지 않는다.
export function turnover(prev: Seen | null, cur: Seen): Turnover[] {
  if (!prev || prev.week === cur.week) return [];
  const out: Turnover[] = [];
  for (const [item, to] of Object.entries(cur.tops)) {
    const from = prev.tops[item];
    if (from && from !== to) out.push({ item, from, to });
  }
  return out;
}
