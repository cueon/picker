import { describe, expect, it } from "vitest";
import { shopHref } from "./shop";

describe("shopHref", () => {
  it("브랜드와 물건 이름을 한 검색어로 묶는다", () => {
    const url = new URL(shopHref("삼성전자", "냉장고"));
    expect(url.hostname).toBe("search.shopping.naver.com");
    expect(url.searchParams.get("query")).toBe("삼성전자 냉장고");
  });
  it("특수문자가 있어도 쿼리가 깨지지 않는다", () => {
    const url = new URL(shopHref("A&B", "c=d"));
    expect(url.searchParams.get("query")).toBe("A&B c=d");
  });
});
