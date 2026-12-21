import { describe, expect, it } from "vitest";
import { agreementLevel, agreementText, dots, highlightText, ratio } from "./agreement";

const ais = [
  { modelId: "openai/gpt", label: "ChatGPT" },
  { modelId: "anthropic/claude", label: "Claude" },
];
const agreement = (count: number, mentions: [number, number]) => ({
  count,
  total: 2,
  cells: [
    { model_id: "openai/gpt", trials: 32, mentions: mentions[0] },
    { model_id: "anthropic/claude", trials: 32, mentions: mentions[1] },
  ],
});

describe("agreementText", () => {
  it("몇 곳 중 몇 곳인지 적는다", () => {
    expect(agreementText({ count: 5, total: 6, cells: [] })).toBe("AI 6곳 중 5곳이 추천");
  });
});

describe("agreementLevel", () => {
  it("전부면 all, 절반을 넘으면 most, 아니면 some", () => {
    expect(agreementLevel({ count: 6, total: 6, cells: [] })).toBe("all");
    expect(agreementLevel({ count: 4, total: 6, cells: [] })).toBe("most");
    expect(agreementLevel({ count: 3, total: 6, cells: [] })).toBe("some");
    expect(agreementLevel({ count: 1, total: 6, cells: [] })).toBe("some");
  });
});

describe("dots", () => {
  it("AI마다 점 하나, 언급이 있으면 켠다", () => {
    const d = dots(ais, agreement(1, [4, 0]));
    expect(d.map((x) => x.on)).toEqual([true, false]);
    expect(d[0].detail).toBe("ChatGPT: 답변 32개 중 4개에서 추천");
    expect(d[1].detail).toBe("Claude: 추천하지 않았어요");
  });
  it("셀이 모자라도 깨지지 않고 추천하지 않은 것으로 본다", () => {
    const d = dots(ais, { count: 0, total: 2, cells: [] });
    expect(d.every((x) => !x.on)).toBe(true);
  });
});

describe("ratio", () => {
  it("몇 곳 중 몇 곳을 짧게 적는다", () => {
    expect(ratio({ count: 5, total: 6, cells: [] })).toBe("5/6");
  });
});

describe("highlightText", () => {
  it("만장일치와 일부만 추천한 경우를 다르게 적는다", () => {
    expect(highlightText({ item: "청소기", name: "로보락", count: 6, total: 6 })).toBe("청소기: 로보락, AI 6곳 모두 추천");
    expect(highlightText({ item: "가구", name: "한샘", count: 2, total: 6 })).toBe("가구: 한샘, AI 6곳 중 2곳만 추천");
  });
});
