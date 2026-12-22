import { beforeEach, describe, expect, it } from "vitest";
import { addDay, loadDays, loadRecord, saveRecord, score, shareText, streak, verdict } from "./quiz";

beforeEach(() => {
  const m = new Map<string, string>();
  (globalThis as unknown as { localStorage: unknown }).localStorage = {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
  };
});

describe("record", () => {
  it("is only kept for the day it was made", () => {
    saveRecord({ date: "2026-12-22", marks: ["O", "X"] });
    expect(loadRecord("2026-12-22")).toEqual({ date: "2026-12-22", marks: ["O", "X"] });
    expect(loadRecord("2026-12-23")).toBeNull();
  });
  it("survives broken data", () => {
    localStorage.setItem("picker-quiz-day", '{"date":"2026-12-22","marks":["Z"]}');
    expect(loadRecord("2026-12-22")).toBeNull();
    localStorage.setItem("picker-quiz-day", "{oops");
    expect(loadRecord("2026-12-22")).toBeNull();
  });
});

describe("streak", () => {
  it("counts the days in a row ending today, or yesterday when today is not done", () => {
    expect(streak(["2026-12-20", "2026-12-21", "2026-12-22"], "2026-12-22")).toBe(3);
    expect(streak(["2026-12-20", "2026-12-21"], "2026-12-22")).toBe(2);
    expect(streak(["2026-12-18", "2026-12-21", "2026-12-22"], "2026-12-22")).toBe(2);
    expect(streak([], "2026-12-22")).toBe(0);
    expect(streak(["2026-12-19"], "2026-12-22")).toBe(0);
  });
  it("works across a month end", () => {
    expect(streak(["2026-12-31", "2027-01-01"], "2027-01-01")).toBe(2);
  });
  it("addDay keeps a day once and in order", () => {
    addDay("2026-12-22");
    addDay("2026-12-21");
    addDay("2026-12-22");
    expect(loadDays()).toEqual(["2026-12-21", "2026-12-22"]);
  });
});

describe("result text", () => {
  it("scores and words the verdict", () => {
    expect(score(["O", "X", "O"])).toBe(2);
    expect(verdict(5, 5)).toBe("AI 마음을 다 읽었어요");
    expect(verdict(3, 5)).toBe("AI 취향을 꽤 알아요");
    expect(verdict(1, 5)).toBe("AI는 생각보다 의외예요");
  });
  it("shares the score and no answers", () => {
    const t = shareText("2026-12-22", ["O", "X", "O", "O", "O"], "https://picker.surfit.kr/quiz/");
    expect(t).toContain("4/5");
    expect(t).toContain("O X O O O");
    expect(t).toContain("https://picker.surfit.kr/quiz/");
  });
});
