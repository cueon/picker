import { describeTrend } from "@/lib/trend";
import type { Trend } from "@/lib/api";

/** Shows how a rank moved since last week; renders nothing without a comparison. */
export function TrendMark({ trend, rank, prevRank }: { trend?: Trend; rank: number; prevRank?: number }) {
  const view = describeTrend(trend, rank, prevRank);
  if (!view) return null;
  return (
    <span className={`trend ${view.kind}`} title={view.label}>
      <span aria-hidden="true">{view.mark}</span>
      <span className="sr-only">{view.label}</span>
    </span>
  );
}
