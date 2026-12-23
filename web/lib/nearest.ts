export type Point = { lat: number; lon: number };

/** 두 지점 사이의 거리(킬로미터). */
export function distanceKm(a: Point, b: Point): number {
  const rad = (d: number) => (d * Math.PI) / 180;
  const dLat = rad(b.lat - a.lat);
  const dLon = rad(b.lon - a.lon);
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(rad(a.lat)) * Math.cos(rad(b.lat)) * Math.sin(dLon / 2) ** 2;
  return 2 * 6371 * Math.asin(Math.sqrt(h));
}

/** 목록에서 가장 가까운 것과 거리. 비어 있으면 null. */
export function nearest<T extends Point>(from: Point, list: T[]): { item: T; km: number } | null {
  let best: { item: T; km: number } | null = null;
  for (const item of list) {
    const km = distanceKm(from, item);
    if (!best || km < best.km) best = { item, km };
  }
  return best;
}
