"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { Footer } from "@/components/Footer";
import { type Card, getBrand } from "@/lib/api";

function BrandView() {
  const id = useSearchParams().get("id") ?? "";
  const [data, setData] = useState<{ week: string; card: Card } | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!id) {
      setError("브랜드를 찾지 못했어요.");
      return;
    }
    getBrand(id)
      .then(setData)
      .catch((e: Error) => setError(e.message));
  }, [id]);

  if (error) {
    return (
      <>
        <p className="error" role="alert">{error}</p>
        <Link className="btn ghost" href="/">처음으로</Link>
      </>
    );
  }
  if (!data) return <p className="hint">불러오는 중…</p>;

  const { card, week } = data;
  const worst = Math.max(...card.appearances.map((a) => a.rank), 5);

  return (
    <>
      <div className="paper">
        <h2>{card.name}</h2>
        <div className="sub">
          AI 순위 {card.summary.categories}곳 · 1위 {card.summary.firstPlace}곳 · 평균 {card.summary.avgRank.toFixed(1)}위
        </div>
        <hr className="rule" />
        {card.appearances.map((a) => (
          <div key={a.category} style={{ padding: "6px 0" }}>
            <div className="row" style={{ padding: 0 }}>
              <span>{a.categoryName}</span>
              <span className="rank">{a.rank}위</span>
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
        <Link className="btn ghost" href="/">다른 물건 보기</Link>
      </div>
      <Footer week={week} />
    </>
  );
}

export default function BrandPage() {
  return (
    <Suspense fallback={<p className="hint">불러오는 중…</p>}>
      <BrandView />
    </Suspense>
  );
}
