import { describe, expect, it } from "vitest";
import { describeTrend } from "./trend";

describe("describeTrend", () => {
  it("올랐으면 몇 계단인지 보여 준다", () => {
    expect(describeTrend("up", 1, 3)).toEqual({
      kind: "up",
      mark: "▲2",
      label: "지난주 3위에서 1위로 올랐어요",
    });
  });
  it("내렸으면 몇 계단인지 보여 준다", () => {
    expect(describeTrend("down", 4, 2)?.mark).toBe("▼2");
  });
  it("같으면 유지, 새로 들어왔으면 NEW", () => {
    expect(describeTrend("same", 2, 2)?.mark).toBe("-");
    expect(describeTrend("new", 3)?.mark).toBe("NEW");
  });
  it("비교할 지난주가 없으면 아무것도 보여 주지 않는다", () => {
    expect(describeTrend(undefined, 1)).toBeNull();
  });
  it("지난 순위가 없는 오름과 내림은 보여 주지 않는다", () => {
    expect(describeTrend("up", 1)).toBeNull();
    expect(describeTrend("down", 3, 0)).toBeNull();
  });
});
