import { describe, expect, it } from "vitest";
import { distanceKm, nearest } from "./nearest";

const seocho = { lat: 37.4837, lon: 127.0324, name: "서초" };
const busan = { lat: 35.1796, lon: 129.0756, name: "부산" };
const jeju = { lat: 33.4996, lon: 126.5312, name: "제주" };

describe("nearest", () => {
  it("measures the distance between Seoul and Busan at about 325 km", () => {
    const km = distanceKm(seocho, busan);
    expect(km).toBeGreaterThan(310);
    expect(km).toBeLessThan(340);
  });

  it("picks the closest region to a point", () => {
    const here = { lat: 35.16, lon: 129.16 }; // 해운대 근처
    const got = nearest(here, [seocho, busan, jeju]);
    expect(got?.item.name).toBe("부산");
    expect(got!.km).toBeLessThan(15);
  });

  it("returns nothing for an empty list", () => {
    expect(nearest({ lat: 37, lon: 127 }, [])).toBeNull();
  });
});
