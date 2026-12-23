import type { AbroadCount, AbroadRow, Origin } from "./api";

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

/** 발견이 가장 잘 보이는 카테고리: 한국어 1위가 한국 브랜드이고 일본어 1위가 일본 브랜드인 것을 먼저, 나머지는 순서대로. */
export function examples(rows: AbroadRow[], n: number): AbroadRow[] {
  const both = (r: AbroadRow) => r.kr[0]?.origin === "KR" && r.jp[0]?.origin === "JP";
  const usable = rows.filter((r) => r.kr.length > 0 && r.jp.length > 0);
  return [...usable.filter(both), ...usable.filter((r) => !both(r))].slice(0, n);
}

/** "대형 가전: 한국어 1위 LG전자(한국 브랜드), 일본어 1위 パナソニック(일본 브랜드)" */
export function evidenceText(r: AbroadRow): string {
  const note = (o: Origin) => (o === "KR" ? "(한국 브랜드)" : o === "JP" ? "(일본 브랜드)" : o === "ETC" ? "(그 밖의 나라)" : "");
  return `${r.label}: 한국어 1위 ${r.kr[0].name}${note(r.kr[0].origin)}, 일본어 1위 ${r.jp[0].name}${note(r.jp[0].origin)}`;
}

/** 두 1위가 서로 다른 나라 브랜드일 때만 "나라가 달라졌다"고 말한다. 이름이 다른 글자로 적힌 같은 브랜드를 다르다고 하지 않기 위해서다. */
export function flipNote(r: AbroadRow): string {
  const a = r.kr[0];
  const b = r.jp[0];
  if (!a || !b) return "";
  if (a.origin && b.origin && a.origin !== b.origin) {
    return `같은 물건인데 한국어로 물으면 ${originText(a.origin)} 브랜드, 일본어로 물으면 ${originText(b.origin)} 브랜드가 1위예요.`;
  }
  if (a.origin && a.origin === b.origin) {
    return `이 물건은 두 언어 모두 ${originText(a.origin)} 브랜드가 1위예요.`;
  }
  return "";
}
