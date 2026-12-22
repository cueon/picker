// 체크리스트에서 "샀어요"로 표시한 항목. 이 브라우저(localStorage)에만 저장하고 서버로 보내지 않는다.
const PREFIX = "picker-bought:";

export function loadBought(id: string): string[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(PREFIX + id) ?? "[]");
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

export function saveBought(id: string, labels: string[]): void {
  try {
    if (labels.length === 0) localStorage.removeItem(PREFIX + id);
    else localStorage.setItem(PREFIX + id, JSON.stringify(labels));
  } catch {
    // 저장소를 못 쓰는 브라우저(사생활 보호 모드 등)에서도 체크 자체는 화면에서 동작한다.
  }
}

export function toggleBought(labels: string[], label: string): string[] {
  return labels.includes(label) ? labels.filter((l) => l !== label) : [...labels, label];
}

// 지금 목록에 있는 항목만 센다. 항목이 바뀌어도 옛 표시가 개수를 부풀리지 않는다.
export function countBought(labels: string[], current: string[]): number {
  const set = new Set(current);
  return labels.filter((l) => set.has(l)).length;
}
