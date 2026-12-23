import type { PlaceKind } from "./api";

/** 지금의 날씨. 기온은 섭씨, 바람은 초속 미터, 강수는 밀리미터. */
export type Weather = { code: number; temp: number; feels: number; precip: number; wind: number };

export type Verdict = {
  /** "indoor" 면 실내 장소를, "outdoor" 면 야외 장소를 먼저 보여 준다. 날씨를 모르면 "none". */
  mode: "indoor" | "outdoor" | "none";
  /** 날씨를 한 줄로: "비, 4도" */
  summary: string;
  /** 왜 그렇게 정했는지. 화면에 그대로 보여 준다. */
  reason: string;
};

const RAIN = new Set([51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 80, 81, 82]);
const SNOW = new Set([71, 73, 75, 77, 85, 86]);
const THUNDER = new Set([95, 96, 99]);

/** WMO 날씨 코드를 한국어로. */
export function skyText(code: number): string {
  if (code === 0) return "맑음";
  if (code === 1 || code === 2) return "구름 조금";
  if (code === 3) return "흐림";
  if (code === 45 || code === 48) return "안개";
  if (RAIN.has(code)) return "비";
  if (SNOW.has(code)) return "눈";
  if (THUNDER.has(code)) return "천둥 번개";
  return "흐림";
}

const COLD = 0; // 체감 이 온도 이하면 밖에 오래 있기 힘들다고 본다.
const HOT = 31;
const WINDY = 10; // 초속 미터

/**
 * 날씨로 실내와 야외 중 어느 쪽을 먼저 보여 줄지 정한다. 기준은 Picker가 정한 것이고
 * GenRank.com 이 말하는 것이 아니다: 비나 눈이나 천둥, 체감 0도 이하, 체감 31도 이상,
 * 초속 10미터 이상의 바람이면 실내, 아니면 야외.
 */
export function judge(w: Weather | null, place: string): Verdict {
  if (!w) {
    return { mode: "none", summary: "", reason: "날씨를 불러오지 못해서 기본 순서로 보여 드려요." };
  }
  const sky = skyText(w.code);
  const summary = `${sky}, ${Math.round(w.temp)}도`;
  const wet = RAIN.has(w.code) || SNOW.has(w.code) || THUNDER.has(w.code) || w.precip >= 0.1;
  const feels = Math.round(w.feels);
  let why = "";
  if (wet) why = w.code && SNOW.has(w.code) ? "눈이 오고 있어서" : THUNDER.has(w.code) ? "천둥 번개가 쳐서" : "비가 오고 있어서";
  else if (w.feels <= COLD) why = `체감 ${feels}도로 추워서`;
  else if (w.feels >= HOT) why = `체감 ${feels}도로 더워서`;
  else if (w.wind >= WINDY) why = `바람이 초속 ${Math.round(w.wind)}미터로 세서`;
  if (why) {
    return { mode: "indoor", summary, reason: `지금 ${place}은 ${summary}예요. ${why} 실내인 곳을 먼저 보여 드려요.` };
  }
  return {
    mode: "outdoor",
    summary,
    reason: `지금 ${place}은 ${summary}이고 비도 바람도 심하지 않아요. 바깥에 나가기 좋아서 야외인 곳을 먼저 보여 드려요.`,
  };
}

/** 판단에 따라 종류의 순서를 바꾼다. 같은 쪽끼리는 원래 순서를 지킨다. */
export function orderKinds<T extends { kind: PlaceKind }>(boards: T[], mode: Verdict["mode"]): T[] {
  if (mode === "none") return boards;
  const first = mode === "indoor";
  return [...boards.filter((b) => b.kind.indoor === first), ...boards.filter((b) => b.kind.indoor !== first)];
}

/** Open-Meteo 의 현재 날씨 요청 주소. 키가 필요 없고, 좌표는 지역의 중심이다. */
export function weatherUrl(lat: number, lon: number): string {
  const q = new URLSearchParams({
    latitude: lat.toFixed(4),
    longitude: lon.toFixed(4),
    current: "temperature_2m,apparent_temperature,precipitation,weather_code,wind_speed_10m",
    wind_speed_unit: "ms",
    timezone: "Asia/Seoul",
  });
  return `https://api.open-meteo.com/v1/forecast?${q.toString()}`;
}

/** Open-Meteo 응답에서 현재 날씨를 읽는다. 모양이 다르면 null. */
export function parseWeather(body: unknown): Weather | null {
  const c = (body as { current?: Record<string, unknown> } | null)?.current;
  if (!c) return null;
  const n = (k: string) => (typeof c[k] === "number" ? (c[k] as number) : NaN);
  const w = { code: n("weather_code"), temp: n("temperature_2m"), feels: n("apparent_temperature"), precip: n("precipitation"), wind: n("wind_speed_10m") };
  return Object.values(w).every(Number.isFinite) ? w : null;
}

export async function fetchWeather(lat: number, lon: number): Promise<Weather | null> {
  try {
    const res = await fetch(weatherUrl(lat, lon));
    if (!res.ok) return null;
    return parseWeather(await res.json());
  } catch {
    return null;
  }
}
