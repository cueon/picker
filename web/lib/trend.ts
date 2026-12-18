import type { Trend } from "./api";

export type TrendView = { kind: Trend; mark: string; label: string };

/**
 * How a rank moved since last week, as a short mark for the screen and a full
 * sentence for screen readers. Returns null when there is nothing to compare,
 * for example in the first week.
 */
export function describeTrend(trend: Trend | undefined, rank: number, prevRank?: number): TrendView | null {
  switch (trend) {
    case "up":
      if (!prevRank) return null;
      return { kind: "up", mark: `▲${prevRank - rank}`, label: `지난주 ${prevRank}위에서 ${rank}위로 올랐어요` };
    case "down":
      if (!prevRank) return null;
      return { kind: "down", mark: `▼${rank - prevRank}`, label: `지난주 ${prevRank}위에서 ${rank}위로 내렸어요` };
    case "same":
      return { kind: "same", mark: "-", label: `지난주와 같은 ${rank}위예요` };
    case "new":
      return { kind: "new", mark: "NEW", label: "지난주에는 이 순위에 없었어요" };
    default:
      return null;
  }
}
