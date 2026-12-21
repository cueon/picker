import { describe, expect, it } from "vitest";
import { isShoppable, searchable } from "./query";

describe("searchable", () => {
  it("앞뒤 공백을 지운다", () => {
    expect(searchable("  냉장고 ")).toBe("냉장고");
  });
  it("한 글자나 빈 입력은 검색하지 않는다", () => {
    expect(searchable("")).toBe("");
    expect(searchable(" 가 ")).toBe("");
  });
  it("두 글자부터 검색한다", () => {
    expect(searchable("tv")).toBe("tv");
  });
});

describe("isShoppable", () => {
  it("제품 카테고리만 쇼핑으로 이어 준다", () => {
    expect(isShoppable("products-home-vacuums")).toBe(true);
    expect(isShoppable("services-logistics-moving")).toBe(false);
    expect(isShoppable("software-ai-image")).toBe(false);
  });
});
