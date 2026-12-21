import { describe, expect, it } from "vitest";
import type { Highlight } from "./api";
import { hasConsensus, hook, shareText } from "./consensus";

const h = (item: string, name: string, rank: number, count: number, total = 6): Highlight => ({
  item,
  name,
  rank,
  count,
  total,
  brandId: name,
  cells: [],
});

describe("hasConsensus", () => {
  it("준비가 끝났고 보여 줄 것이 있을 때만 참이다", () => {
    expect(hasConsensus({ agreementReady: true, unanimous: [h("a", "b", 1, 6)], split: [] })).toBe(true);
    expect(hasConsensus({ agreementReady: true, unanimous: [], split: [h("a", "b", 1, 3)] })).toBe(true);
    expect(hasConsensus({ agreementReady: false, unanimous: [h("a", "b", 1, 6)], split: [] })).toBe(false);
    expect(hasConsensus({ agreementReady: true, unanimous: [], split: [] })).toBe(false);
  });
});

describe("hook", () => {
  it("갈린 것이 있으면 그것을 앞세운다", () => {
    const line = hook({ unanimous: [h("스마트폰", "갤럭시", 1, 6)], split: [h("노트북", "LG 그램", 1, 3)] });
    expect(line).toBe("노트북 1위 LG 그램: AI 6곳 중 3곳만 추천");
  });
  it("갈린 것이 없으면 만장일치를 쓴다", () => {
    expect(hook({ unanimous: [h("필기구", "라미 사파리", 1, 6)], split: [] })).toBe("필기구 1위 라미 사파리: AI 6곳이 모두 추천");
  });
  it("둘 다 없으면 null", () => {
    expect(hook({ unanimous: [], split: [] })).toBeNull();
  });
  it("이름 끝 글자에 따라 달라지는 조사를 쓰지 않는다", () => {
    expect(hook({ unanimous: [], split: [h("청소기", "Dyson", 2, 2)] })).not.toMatch(/(은|는|이|가)\s/);
  });
});

describe("shareText", () => {
  it("제목과 한 줄을 줄바꿈으로 잇는다", () => {
    expect(shareText("입학 준비", { unanimous: [], split: [h("노트북", "LG 그램", 1, 3)] })).toBe(
      "입학 준비 준비물, AI 합의 영수증\n노트북 1위 LG 그램: AI 6곳 중 3곳만 추천",
    );
  });
  it("한 줄이 없으면 제목만", () => {
    expect(shareText("입학 준비", { unanimous: [], split: [] })).toBe("입학 준비 준비물, AI 합의 영수증");
  });
});
