// 기준일(입주일, 입학일)을 정하면 항목마다 "며칠 전에 챙길지"를 날짜로 펼친다.
// 날짜는 시간대에 흔들리지 않게 UTC 자정의 달력 날짜(YYYY-MM-DD)로만 다룬다.
import type { SituationItem } from "./api";

const KEY = "picker-date:";
const PATTERN = /^\d{4}-\d{2}-\d{2}$/;
const PAST_DAYS = 30; // 서버가 받는 범위와 같다: 한 달 전부터 2년 안

export function isDay(s: string): boolean {
  if (!PATTERN.test(s)) return false;
  const d = new Date(`${s}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === s;
}

export function shiftDay(day: string, delta: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + delta);
  return d.toISOString().slice(0, 10);
}

export function todayLocal(now: Date = new Date()): string {
  const m = String(now.getMonth() + 1).padStart(2, "0");
  const d = String(now.getDate()).padStart(2, "0");
  return `${now.getFullYear()}-${m}-${d}`;
}

/** 고를 수 있는 날짜의 처음과 끝. 서버가 거절하지 않도록 끝은 하루 안쪽으로 잡는다. */
export function dayRange(today: string): { min: string; max: string } {
  const [y, m, d] = today.split("-").map(Number);
  return { min: shiftDay(today, -PAST_DAYS), max: shiftDay(`${y + 2}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`, -1) };
}

export function inRange(day: string, today: string): boolean {
  const { min, max } = dayRange(today);
  return isDay(day) && day >= min && day <= max;
}

const WEEKDAYS = "일월화수목금토";

/** "2월 16일(화)" */
export function dayText(day: string): string {
  const d = new Date(`${day}T00:00:00Z`);
  return `${d.getUTCMonth() + 1}월 ${d.getUTCDate()}일(${WEEKDAYS[d.getUTCDay()]})`;
}

/** "입주일 14일 전", 0이면 "입주일 당일" */
export function leadText(anchor: string, lead: number): string {
  return lead <= 0 ? `${anchor} 당일` : `${anchor} ${lead}일 전`;
}

export type Stop = { day: string; lead: number; items: SituationItem[] };

/** 날짜가 이른 순서로 묶는다. 같은 날은 체크리스트 순서를 지킨다. */
export function plan(items: SituationItem[], anchorDay: string): Stop[] {
  const byLead = new Map<number, SituationItem[]>();
  for (const it of items) {
    const lead = it.lead ?? 0;
    byLead.set(lead, [...(byLead.get(lead) ?? []), it]);
  }
  return [...byLead.entries()]
    .sort((a, b) => b[0] - a[0])
    .map(([lead, list]) => ({ day: shiftDay(anchorDay, -lead), lead, items: list }));
}

export function calendarPath(id: string, day: string): string {
  return `/api/situations/${encodeURIComponent(id)}/calendar.ics?date=${day}`;
}

export function loadDay(id: string, today: string): string {
  try {
    const v = localStorage.getItem(KEY + id) ?? "";
    return inRange(v, today) ? v : "";
  } catch {
    return "";
  }
}

export function saveDay(id: string, day: string): void {
  try {
    if (day) localStorage.setItem(KEY + id, day);
    else localStorage.removeItem(KEY + id);
  } catch {
    // 저장소를 못 쓰는 브라우저에서도 날짜 선택은 화면에서 동작한다.
  }
}

/** 오늘부터 기준일까지 남은 날수. 지났으면 음수. */
export function daysUntil(day: string, today: string): number {
  return Math.round((Date.parse(`${day}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86400000);
}

/** 오늘이거나 오늘 이후 중 가장 이른 일정. 모두 지났으면 null. */
export function nextStop(stops: Stop[], today: string): Stop | null {
  return stops.find((s) => s.day >= today) ?? null;
}
