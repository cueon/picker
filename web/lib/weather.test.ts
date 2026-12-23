import { describe, expect, it } from "vitest";
import type { PlaceKind } from "./api";
import { judge, orderKinds, parseWeather, skyText, weatherUrl, type Weather } from "./weather";

const clear: Weather = { code: 0, temp: 15, feels: 14, precip: 0, wind: 2 };

describe("judge", () => {
  it("sends people indoors when it rains, and says why", () => {
    const v = judge({ ...clear, code: 63, precip: 1.2, temp: 4, feels: 8 });
    expect(v.mode).toBe("indoor");
    expect(v.summary).toBe("비, 4도");
    expect(v.reason).toContain("비가 오고 있어서");
    expect(v.reason).toBe("비가 오고 있어서 실내인 곳을 먼저 보여 드려요.");
  });

  it("treats snow, thunder and any measured rain as wet", () => {
    expect(judge({ ...clear, code: 73 }).reason).toContain("눈이 오고 있어서");
    expect(judge({ ...clear, code: 95 }).reason).toContain("천둥 번개");
    expect(judge({ ...clear, code: 3, precip: 0.2 }).mode).toBe("indoor");
  });

  it("sends people indoors when it is cold, hot or very windy", () => {
    expect(judge({ ...clear, temp: 3, feels: -2 }).reason).toContain("체감 -2도로 추워서");
    expect(judge({ ...clear, temp: 7, feels: 5 }).mode).toBe("indoor");
    expect(judge({ ...clear, temp: 8, feels: 6 }).mode).toBe("outdoor");
    expect(judge({ ...clear, temp: 33, feels: 36 }).reason).toContain("체감 36도로 더워서");
    expect(judge({ ...clear, wind: 12 }).reason).toContain("초속 12미터로 세서");
  });

  it("sends people outdoors on a mild dry day", () => {
    const v = judge(clear);
    expect(v.mode).toBe("outdoor");
    expect(v.reason).toContain("야외인 곳을 먼저");
  });

  it("claims nothing when the weather could not be read", () => {
    const v = judge(null);
    expect(v.mode).toBe("none");
    expect(v.summary).toBe("");
    expect(v.reason).toContain("기본 순서");
  });
});

describe("orderKinds", () => {
  const boards = [
    { kind: { key: "cafe", label: "카페", indoor: true } as PlaceKind },
    { kind: { key: "camp", label: "캠핑장", indoor: false } as PlaceKind },
    { kind: { key: "study", label: "스터디카페", indoor: true } as PlaceKind },
    { kind: { key: "golf", label: "골프장", indoor: false } as PlaceKind },
  ];
  const keys = (m: "indoor" | "outdoor" | "none") => orderKinds(boards, m).map((b) => b.kind.key);

  it("puts the matching side first and keeps the order within each side", () => {
    expect(keys("indoor")).toEqual(["cafe", "study", "camp", "golf"]);
    expect(keys("outdoor")).toEqual(["camp", "golf", "cafe", "study"]);
  });

  it("leaves the order alone without a verdict", () => {
    expect(keys("none")).toEqual(["cafe", "camp", "study", "golf"]);
  });
});

describe("weather data", () => {
  it("reads the current block of the answer", () => {
    const w = parseWeather({ current: { temperature_2m: 4.2, apparent_temperature: 1.1, precipitation: 0.4, weather_code: 61, wind_speed_10m: 3.3 } });
    expect(w).toEqual({ code: 61, temp: 4.2, feels: 1.1, precip: 0.4, wind: 3.3 });
  });

  it("refuses an answer with a missing field", () => {
    expect(parseWeather({ current: { temperature_2m: 4 } })).toBeNull();
    expect(parseWeather({})).toBeNull();
    expect(parseWeather(null)).toBeNull();
  });

  it("asks at the region's coordinates in metres per second", () => {
    const u = weatherUrl(37.4837, 127.0324);
    expect(u).toContain("latitude=37.4837");
    expect(u).toContain("longitude=127.0324");
    expect(u).toContain("wind_speed_unit=ms");
  });

  it("names the sky", () => {
    expect([0, 2, 3, 45, 61, 73, 95].map(skyText)).toEqual(["맑음", "구름 조금", "흐림", "안개", "비", "눈", "천둥 번개"]);
  });
});
