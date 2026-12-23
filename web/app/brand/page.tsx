"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense } from "react";
import { Footer } from "@/components/Footer";
import { ErrorBox, Loading } from "@/components/StateViews";
import { TrendMark } from "@/components/TrendMark";
import { getBrand } from "@/lib/api";
import { pathSegment } from "@/lib/route";
import { useLoad } from "@/lib/useLoad";

function BrandView() {
  const id = useSearchParams().get("id") || pathSegment("brand");
  const { data, error, retryable, retry } = useLoad(() => getBrand(id), id);

  if (!id) return <ErrorBox message="브랜드를 찾지 못했어요." />;
  if (error) return <ErrorBox message={error} onRetry={retryable ? retry : undefined} />;
  if (!data) return <Loading label="명함을 만드는 중" />;

  const { card, week, prevWeek } = data;
  const worst = Math.max(...card.appearances.map((a) => a.rank), 5);

  return (
    <>
      <div className="paper">
        <h2>{card.name}</h2>
        <div className="sub">
          AI 순위 {card.summary.categories}곳, 1위 {card.summary.firstPlace}곳, 평균 {card.summary.avgRank.toFixed(1)}위
        </div>
        <hr className="rule" />
        {card.appearances.map((a) => (
          <div key={a.category} style={{ padding: "6px 0" }}>
            <div className="row" style={{ padding: 0 }}>
              <span>{a.categoryName}</span>
              <span className="rank">
                {a.rank}위 <TrendMark trend={a.trend} rank={a.rank} prevRank={a.prevRank} />
              </span>
            </div>
            <div className="bar" aria-hidden="true">
              <span style={{ width: `${(1 - (a.rank - 1) / worst) * 100}%` }} />
            </div>
          </div>
        ))}
        {card.coBrands.length > 0 && (
          <>
            <hr className="rule" />
            <div>AI가 같이 추천하는 브랜드</div>
            {card.coBrands.map((c) => (
              <div className="row" key={c.id}>
                <Link href={`/brand/?id=${encodeURIComponent(c.id)}`}>{c.name}</Link>
                <span className="rank">{c.shared}곳 함께</span>
              </div>
            ))}
          </>
        )}
        <div className="source">출처: GenRank.com</div>
      </div>
      <div className="actions">
        <Link className="btn ghost" href="/">
          처음으로
        </Link>
      </div>
      {prevWeek && <p className="hint">▲▼는 {prevWeek} 대비 순위 변화예요.</p>}
      <Footer week={week} />
    </>
  );
}

export default function BrandPage() {
  return (
    <Suspense fallback={<Loading label="불러오는 중" />}>
      <BrandView />
    </Suspense>
  );
}
