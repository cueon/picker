import { beforeEach, describe, expect, it } from "vitest";
import { loadSeen, saveSeen, turnover } from "./seen";

beforeEach(() => {
  const m = new Map<string, string>();
  (globalThis as unknown as { localStorage: unknown }).localStorage = {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
  };
});

describe("turnover", () => {
  const prev = { week: "2026-12-13", tops: { 노트북: "LG 그램", 필기구: "라미" } };
  it("lists first places that changed since the last visit, in a later week", () => {
    const cur = { week: "2026-12-20", tops: { 노트북: "맥북", 필기구: "라미", 신발: "나이키" } };
    expect(turnover(prev, cur)).toEqual([{ item: "노트북", from: "LG 그램", to: "맥북" }]);
  });
  it("says nothing on the first visit or in the same week", () => {
    expect(turnover(null, prev)).toEqual([]);
    expect(turnover(prev, { week: "2026-12-13", tops: { 노트북: "맥북" } })).toEqual([]);
  });
});

describe("seen storage", () => {
  it("round trips and ignores broken data", () => {
    saveSeen("a", prevSeen());
    expect(loadSeen("a")).toEqual(prevSeen());
    localStorage.setItem("picker-seen:b", "{oops");
    expect(loadSeen("b")).toBeNull();
    expect(loadSeen("none")).toBeNull();
  });
});

function prevSeen() {
  return { week: "2026-12-13", tops: { 노트북: "LG 그램" } };
}
