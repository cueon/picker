"use client";

import { toPng } from "html-to-image";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useRef, useState } from "react";
import { Footer } from "@/components/Footer";
import { type SituationResult, getSituation } from "@/lib/api";
import { shopHref } from "@/lib/shop";

function SituationView() {
  const id = useSearchParams().get("id") ?? "";
  const paper = useRef<HTMLDivElement>(null);
  const [data, setData] = useState<SituationResult | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!id) {
      setError("상황을 찾지 못했어요.");
      return;
    }
    getSituation(id)
      .then(setData)
      .catch((e: Error) => setError(e.message));
  }, [id]);

  async function save() {
    if (!paper.current) return;
    const url = await toPng(paper.current, {
      pixelRatio: 2,
      backgroundColor: "#fffdf8",
      // 구매 링크는 화면용이라 저장 이미지에서는 뺀다.
      filter: (node) => !(node instanceof HTMLElement && node.classList.contains("shop")),
    });
    const a = document.createElement("a");
    a.href = url;
    a.download = `picklist-${id}.png`;
    a.click();
  }

  if (error) {
    return (
      <>
        <p className="error" role="alert">{error}</p>
        <Link className="btn ghost" href="/">처음으로</Link>
      </>
    );
  }
  if (!data) return <p className="hint">목록을 만드는 중…</p>;

  return (
    <>
      <div className="paper" ref={paper}>
        <h2>{data.name} 준비물</h2>
        <div className="sub">AI 추천 · 기준 {data.week}</div>
        <hr className="rule" />
        {data.items.map((item) => (
          <div className="item" key={item.label}>
            <div className="item-title">{item.label}</div>
            {item.found ? (
              item.picks.map((p) => (
                <div className="row pick" key={p.brandId}>
                  <span>
                    {p.rank}위{" "}
                    <Link href={`/brand/?id=${encodeURIComponent(p.brandId)}`}>{p.name}</Link>
                  </span>
                  {!item.service && (
                    <a
                      className="shop"
                      href={shopHref(p.name, item.label)}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      사러 가기 ↗
                    </a>
                  )}
                </div>
              ))
            ) : (
              <div className="note">이번 주 순위 데이터가 없어요</div>
            )}
          </div>
        ))}
        <hr className="rule" />
        <div className="row total">
          <span>AI 추천이 있는 항목</span>
          <span>
            {data.found} / {data.items.length}
          </span>
        </div>
        <div className="source">출처: GenRank.com</div>
      </div>

      <div className="actions">
        <button className="btn" onClick={save}>이미지로 저장</button>
        <Link className="btn ghost" href="/">다른 상황 보기</Link>
      </div>
      <p className="hint">
        AI가 많이 꼽은 브랜드 순서예요. 가격과 후기는 쇼핑몰에서 확인해 주세요. 브랜드 이름을 누르면 그 브랜드의 명함을 볼 수 있어요.
      </p>
      <Footer week={data.week} />
    </>
  );
}

export default function SituationPage() {
  return (
    <Suspense fallback={<p className="hint">불러오는 중…</p>}>
      <SituationView />
    </Suspense>
  );
}
