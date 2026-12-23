import type { AbroadCount, Origin } from "./api";

/** 국적 표시. 표에 없는 브랜드는 비워 둔다. */
export function originText(o: Origin): string {
  switch (o) {
    case "KR":
      return "한국";
    case "JP":
      return "일본";
    case "ETC":
      return "그 밖의 나라";
    default:
      return "";
  }
}

/** 한 나라 AI의 1위가 자국 브랜드였던 카테고리 수를 한 줄로. 국적을 아는 것만 센다. */
export function homeText(country: "한국어" | "일본어", brand: "한국" | "일본", c: AbroadCount): string {
  if (c.classified === 0) return "";
  return `${country}로 물으면 1위가 ${brand} 브랜드인 카테고리: ${c.classified}개 중 ${c.home}개`;
}

export function share(c: AbroadCount): number {
  return c.classified === 0 ? 0 : Math.round((c.home / c.classified) * 100);
}
