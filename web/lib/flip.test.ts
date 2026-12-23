import { describe, expect, it } from "vitest";
import { flipNote } from "./abroad";
import type { AbroadRow } from "./api";

const row = (kr: "KR" | "JP" | "ETC" | "", jp: "KR" | "JP" | "ETC" | ""): AbroadRow => ({
  key: "k",
  label: "대형 가전",
  kr: [{ rank: 1, name: "A", origin: kr }],
  jp: [{ rank: 1, name: "B", origin: jp }],
});

describe("flipNote", () => {
  it("says the country changed only when both first places have a known, different country", () => {
    expect(flipNote(row("KR", "JP"))).toBe("같은 물건인데 한국어로 물으면 한국 브랜드, 일본어로 물으면 일본 브랜드가 1위예요.");
  });

  it("says nothing was different when the countries are the same", () => {
    expect(flipNote(row("ETC", "ETC"))).toBe("이 물건은 두 언어 모두 그 밖의 나라 브랜드가 1위예요.");
  });

  it("claims nothing when a country is unknown", () => {
    expect(flipNote(row("", "JP"))).toBe("");
    expect(flipNote(row("KR", ""))).toBe("");
  });

  it("claims nothing for a category one language has not answered", () => {
    expect(flipNote({ key: "k", label: "x", kr: [], jp: [] })).toBe("");
  });
});
