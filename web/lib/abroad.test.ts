import { describe, expect, it } from "vitest";
import type { AbroadRow } from "./api";
import { evidenceText, examples, homeText, originText, share } from "./abroad";

describe("abroad text", () => {
  it("names the origins the table knows and leaves the rest empty", () => {
    expect(originText("KR")).toBe("한국");
    expect(originText("JP")).toBe("일본");
    expect(originText("ETC")).toBe("그 밖의 나라");
    expect(originText("")).toBe("");
  });

  it("counts only the categories whose first place has a known origin", () => {
    expect(homeText("한국어", "한국", { home: 7, classified: 17, categories: 19 })).toBe("한국어로 물으면 1위가 한국 브랜드인 카테고리: 17개 중 7개");
    expect(homeText("일본어", "일본", { home: 0, classified: 0, categories: 3 })).toBe("");
  });

  it("rounds the share and survives an empty count", () => {
    expect(share({ home: 7, classified: 17, categories: 19 })).toBe(41);
    expect(share({ home: 0, classified: 0, categories: 0 })).toBe(0);
  });
});

const row = (label: string, kr: string, kro: "KR" | "JP" | "ETC" | "", jp: string, jpo: "KR" | "JP" | "ETC" | ""): AbroadRow => ({
  key: label, label, kr: [{ rank: 1, name: kr, origin: kro }], jp: [{ rank: 1, name: jp, origin: jpo }],
});

describe("evidence", () => {
  const rows = [row("청소기", "로보락", "ETC", "Eufy", "ETC"), row("대형 가전", "LG전자", "KR", "パナソニック", "JP"), row("가구", "한샘", "KR", "ニトリ", "JP")];

  it("puts the categories that show the finding first", () => {
    expect(examples(rows, 2).map((r) => r.label)).toEqual(["대형 가전", "가구"]);
    expect(examples(rows, 5).map((r) => r.label)).toEqual(["대형 가전", "가구", "청소기"]);
  });

  it("writes both first places with their origin", () => {
    expect(evidenceText(rows[1])).toBe("대형 가전: 한국어 1위 LG전자(한국 브랜드), 일본어 1위 パナソニック(일본 브랜드)");
  });

  it("skips a category that one market has not answered", () => {
    expect(examples([{ key: "x", label: "x", kr: [], jp: [] }], 3)).toEqual([]);
  });
});
