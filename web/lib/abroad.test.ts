import { describe, expect, it } from "vitest";
import { homeText, originText, share } from "./abroad";

describe("abroad text", () => {
  it("names the origins the table knows and leaves the rest empty", () => {
    expect(originText("KR")).toBe("한국");
    expect(originText("JP")).toBe("일본");
    expect(originText("ETC")).toBe("그 밖의 나라");
    expect(originText("")).toBe("");
  });

  it("counts only the categories whose first place has a known origin", () => {
    expect(homeText("한국어", "한국", { home: 7, classified: 17, categories: 19 })).toBe("한국어로 물으면 1위가 한국 브랜드인 카테고리: 17개 중 7개");
    expect(homeText("일본어", "일본", { home: 0, classified: 0, categories: 3 })).toBe("");
  });

  it("rounds the share and survives an empty count", () => {
    expect(share({ home: 7, classified: 17, categories: 19 })).toBe(41);
    expect(share({ home: 0, classified: 0, categories: 0 })).toBe(0);
  });
});
