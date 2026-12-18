"use client";

import { toPng } from "html-to-image";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useRef, useState } from "react";
import { Footer } from "@/components/Footer";
import { type Receipt, makeReceipt } from "@/lib/api";

function ReceiptView() {
  const params = useSearchParams();
  const key = params.getAll("i").join("\n");
  const paper = useRef<HTMLDivElement>(null);
  const [receipt, setReceipt] = useState<Receipt | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    const items = key ? key.split("\n") : [];
    if (items.length === 0) {
      setError("물건을 하나 이상 입력해 주세요.");
      return;
    }
    makeReceipt(items)
      .then(setReceipt)
      .catch((e: Error) => setError(e.message));
  }, [key]);

  async function save() {
    if (!paper.current) return;
    const url = await toPng(paper.current, { pixelRatio: 2, backgroundColor: "#fffdf8" });
    const a = document.createElement("a");
    a.href = url;
    a.download = "picklist-receipt.png";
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
  if (!receipt) return <p className="hint">영수증을 뽑는 중…</p>;

  return (
    <>
      <div className="paper" ref={paper}>
        <h2>픽리스트 영수증</h2>
        <div className="sub">기준 {receipt.week}</div>
        <hr className="rule" />
        {receipt.lines.map((l) => (
          <div className="row" key={l.input}>
            <div>
              {l.status === "matched" && l.brand ? (
                <Link href={`/brand/?id=${encodeURIComponent(l.brand.id)}`}>{l.input}</Link>
              ) : (
                l.input
              )}
              {l.status === "matched" && l.best && (
                <span className="note">
                  {l.brand && l.brand.name !== l.input ? `${l.brand.name} · ` : ""}
                  {l.best.categoryName}
                  {l.categories && l.categories > 1 ? ` 외 ${l.categories - 1}곳` : ""}
                </span>
              )}
              {l.status === "suggest" && l.candidates && (
                <span className="note">
                  혹시{" "}
                  {l.candidates.map((c, i) => (
                    <span key={c.id}>
                      {i > 0 && ", "}
                      <Link href={`/brand/?id=${encodeURIComponent(c.id)}`}>{c.name}</Link>
                    </span>
                  ))}
                  ?
                </span>
              )}
            </div>
            <div className="rank">
              {l.status === "matched" && l.best ? `${l.best.rank}위` : l.status === "suggest" ? "확인 필요" : "순위 밖"}
            </div>
          </div>
        ))}
        <hr className="rule" />
        <div className="row total">
          <span>AI가 추천하는 물건</span>
          <span>
            {receipt.summary.matched} / {receipt.summary.total}
          </span>
        </div>
        <div className="source">출처: GenRank.com</div>
      </div>

      <div className="actions">
        <button className="btn" onClick={save}>이미지로 저장</button>
        <Link className="btn ghost" href="/">다시 뽑기</Link>
      </div>
      <p className="hint">줄의 이름을 누르면 그 브랜드의 명함을 볼 수 있어요.</p>
      <Footer week={receipt.week} />
    </>
  );
}

export default function ReceiptPage() {
  return (
    <Suspense fallback={<p className="hint">불러오는 중…</p>}>
      <ReceiptView />
    </Suspense>
  );
}

