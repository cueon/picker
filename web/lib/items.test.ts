import { describe, expect, it } from "vitest";
import { parseItems, receiptHref } from "./items";

describe("parseItems", () => {
  it("쉼표와 줄바꿈으로 나누고 공백을 정리한다", () => {
    expect(parseItems("에어팟, 신라면\n노션 ,, ")).toEqual(["에어팟", "신라면", "노션"]);
  });
  it("전각 쉼표도 구분자로 본다", () => {
    expect(parseItems("가，나、다")).toEqual(["가", "나", "다"]);
  });
  it("빈 입력은 빈 목록", () => {
    expect(parseItems("  \n ")).toEqual([]);
  });
});

describe("receiptHref", () => {
  it("물건마다 i 파라미터를 붙인다", () => {
    expect(receiptHref(["a b", "c"])).toBe("/receipt/?i=a+b&i=c");
  });
});
