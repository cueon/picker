import { describe, expect, it } from "vitest";
import { eulReul } from "./josa";

describe("eulReul", () => {
  it("picks 를 after a vowel and 을 after a final consonant", () => {
    expect(eulReul("평택시")).toBe("평택시를");
    expect(eulReul("부산")).toBe("부산을");
    expect(eulReul("서울 종로구")).toBe("서울 종로구를");
    expect(eulReul("화성 동탄")).toBe("화성 동탄을");
  });

  it("falls back to 를 for a name that does not end in Hangul", () => {
    expect(eulReul("Seoul")).toBe("Seoul를");
  });
});
