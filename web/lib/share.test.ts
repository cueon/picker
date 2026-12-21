import { describe, expect, it } from "vitest";
import { planShare } from "./share";

const file = new File(["x"], "a.png", { type: "image/png" });

describe("planShare", () => {
  it("파일 공유를 허용하는 브라우저는 공유 시트를 쓴다", () => {
    expect(planShare({ share: () => {}, canShare: () => true }, file)).toBe("share");
  });
  it("공유는 되지만 파일은 안 되는 브라우저는 내려받는다", () => {
    expect(planShare({ share: () => {}, canShare: () => false }, file)).toBe("download");
    expect(planShare({ share: () => {} }, file)).toBe("download");
  });
  it("공유를 모르는 브라우저는 내려받는다", () => {
    expect(planShare({}, file)).toBe("download");
    expect(planShare(undefined, file)).toBe("download");
  });
});
