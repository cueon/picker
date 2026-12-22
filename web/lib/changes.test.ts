import { describe, expect, it } from "vitest";
import { changeText } from "./api";

describe("changeText", () => {
  it("says a rise, a fall, a new first place and a new entry", () => {
    expect(changeText({ item: "a", name: "b", rank: 3, prevRank: 4, trend: "up" })).toBe("지난주 4위에서 3위로 올랐어요");
    expect(changeText({ item: "a", name: "b", rank: 2, prevRank: 1, trend: "down" })).toBe("지난주 1위에서 2위로 내려갔어요");
    expect(changeText({ item: "a", name: "b", rank: 1, prevRank: 2, trend: "up" })).toBe("지난주 2위에서 1위로 올라 1위가 바뀌었어요");
    expect(changeText({ item: "a", name: "b", rank: 3, trend: "new" })).toBe("이번 주 새로 순위에 올랐어요");
  });
});
