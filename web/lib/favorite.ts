import type { Favorite } from "./api";

/** "삼성전자, 항목 7개 중 4개" 형태의 한 줄. total은 순위가 있는 항목 수다. */
export function favoriteText(f: Favorite, total: number): string {
  return `${f.name}, 항목 ${total}개 중 ${f.count}개`;
}
