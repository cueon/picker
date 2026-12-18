import { describe, expect, it } from "vitest";
import { favoriteText } from "./favorite";

describe("favoriteText", () => {
  it("몇 개 항목 중 몇 개에 나왔는지 적는다", () => {
    expect(favoriteText({ brandId: "a", name: "삼성전자", count: 4 }, 7)).toBe("삼성전자, 항목 7개 중 4개");
  });
});
