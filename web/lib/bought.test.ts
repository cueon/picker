import { beforeEach, describe, expect, it } from "vitest";
import { countBought, loadBought, saveBought, toggleBought } from "./bought";

function memoryStorage() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
}

beforeEach(() => {
  (globalThis as unknown as { localStorage: unknown }).localStorage = memoryStorage();
});

describe("bought", () => {
  it("keeps the checked labels of one list apart from another", () => {
    saveBought("a", ["노트북"]);
    saveBought("b", ["필기구", "신발"]);
    expect(loadBought("a")).toEqual(["노트북"]);
    expect(loadBought("b")).toEqual(["필기구", "신발"]);
    expect(loadBought("none")).toEqual([]);
  });
  it("forgets a list when nothing is checked", () => {
    saveBought("a", ["노트북"]);
    saveBought("a", []);
    expect(localStorage.getItem("picker-bought:a")).toBeNull();
  });
  it("survives broken stored data", () => {
    localStorage.setItem("picker-bought:x", "{not json");
    expect(loadBought("x")).toEqual([]);
    localStorage.setItem("picker-bought:y", '{"a":1}');
    expect(loadBought("y")).toEqual([]);
  });
  it("toggles a label on and off", () => {
    expect(toggleBought([], "노트북")).toEqual(["노트북"]);
    expect(toggleBought(["노트북", "신발"], "노트북")).toEqual(["신발"]);
  });
  it("counts only labels that are still in the list", () => {
    expect(countBought(["노트북", "옛 항목"], ["노트북", "신발"])).toBe(1);
  });
});
