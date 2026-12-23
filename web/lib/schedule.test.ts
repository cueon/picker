import { beforeEach, describe, expect, it } from "vitest";
import type { SituationItem } from "./api";
import { daysUntil, nextStop, calendarPath, dayRange, dayText, inRange, isDay, leadText, loadDay, plan, saveDay, shiftDay, todayLocal } from "./schedule";

function memoryStorage() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
}

const item = (label: string, lead?: number): SituationItem => ({ label, lead, service: false, found: true, picks: [] });

describe("dates", () => {
  it("accepts only real calendar days", () => {
    expect(isDay("2027-03-02")).toBe(true);
    expect(isDay("2027-02-30")).toBe(false);
    expect(isDay("내일")).toBe(false);
    expect(isDay("")).toBe(false);
  });

  it("counts across months and years", () => {
    expect(shiftDay("2027-03-02", -28)).toBe("2027-02-02");
    expect(shiftDay("2027-01-05", -10)).toBe("2026-12-26");
  });

  it("writes the weekday", () => {
    expect(dayText("2027-03-02")).toBe("3월 2일(화)");
  });

  it("formats today from the local clock", () => {
    expect(todayLocal(new Date(2026, 11, 22, 23, 59))).toBe("2026-12-22");
  });

  it("keeps the range inside what the server accepts", () => {
    expect(dayRange("2026-12-22")).toEqual({ min: "2026-11-22", max: "2028-12-21" });
    expect(inRange("2027-03-02", "2026-12-22")).toBe(true);
    expect(inRange("2026-01-01", "2026-12-22")).toBe(false);
    expect(inRange("2031-01-01", "2026-12-22")).toBe(false);
  });
});

describe("leadText", () => {
  it("says the day itself for 0", () => {
    expect(leadText("입주일", 0)).toBe("입주일 당일");
    expect(leadText("입주일", 14)).toBe("입주일 14일 전");
  });
});

describe("plan", () => {
  it("groups by day, earliest first, keeping checklist order within a day", () => {
    const stops = plan([item("소형 가전", 14), item("대형 가전", 28), item("조명", 14), item("스트리밍")], "2027-03-02");
    expect(stops.map((s) => [s.day, s.items.map((i) => i.label)])).toEqual([
      ["2027-02-02", ["대형 가전"]],
      ["2027-02-16", ["소형 가전", "조명"]],
      ["2027-03-02", ["스트리밍"]],
    ]);
  });
});

describe("calendarPath", () => {
  it("points at the file the server makes", () => {
    expect(calendarPath("living-alone", "2027-03-02")).toBe("/api/situations/living-alone/calendar.ics?date=2027-03-02");
  });
});

describe("saved day", () => {
  beforeEach(() => {
    (globalThis as unknown as { localStorage: unknown }).localStorage = memoryStorage();
  });

  it("round-trips and clears", () => {
    saveDay("a", "2027-03-02");
    expect(loadDay("a", "2026-12-22")).toBe("2027-03-02");
    saveDay("a", "");
    expect(loadDay("a", "2026-12-22")).toBe("");
  });

  it("ignores a saved day that is no longer in range", () => {
    saveDay("a", "2026-01-01");
    expect(loadDay("a", "2026-12-22")).toBe("");
  });
});

describe("daysUntil and nextStop", () => {
  it("counts the days across a month and signs a past day", () => {
    expect(daysUntil("2027-03-02", "2027-02-23")).toBe(7);
    expect(daysUntil("2027-03-02", "2027-03-02")).toBe(0);
    expect(daysUntil("2027-03-02", "2027-03-05")).toBe(-3);
  });

  it("picks the first stop that is today or later", () => {
    const stops = plan([item("대형", 28), item("소형", 14), item("스트리밍", 0)], "2027-03-02");
    expect(nextStop(stops, "2027-02-10")?.items[0].label).toBe("소형");
    expect(nextStop(stops, "2027-02-16")?.items[0].label).toBe("소형");
    expect(nextStop(stops, "2027-03-03")).toBeNull();
  });
});
