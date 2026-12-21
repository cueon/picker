"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { HeroArt } from "@/components/Art";
import { Footer } from "@/components/Footer";
import { SearchBox } from "@/components/SearchBox";
import { ErrorBox, Loading } from "@/components/StateViews";
import { type Status, getSituations, getStatus } from "@/lib/api";
import { parseItems, receiptHref } from "@/lib/items";
import { useLoad } from "@/lib/useLoad";

export default function Home() {
  const router = useRouter();
  const [searching, setSearching] = useState(false);
  const [text, setText] = useState("");
  const list = useLoad(getSituations, "situations");
  // 상태는 안내 문구에만 쓰므로, 못 받아도 화면을 막지 않는다.
  const status = useLoad<Status>(() => getStatus().catch(() => ({ ready: true })), "status").data;

  const items = parseItems(text);
  const situations = list.data?.situations ?? [];

  return (
    <>
      <div className="hero">
        <h1>
          뭐 사지?
          <br />
          <span className="accent">AI한테 물어봐요</span>
        </h1>
        <HeroArt className="hero-art" />
      </div>
      <p className="lead">물건이나 브랜드를 검색하면, AI가 많이 추천한 브랜드를 순위로 보여 드려요.</p>

      {status && !status.ready && (
        <p className="hint" role="status">
          순위 데이터를 처음 모으는 중이에요. 몇 분 뒤에 다시 와 주세요.
        </p>
      )}

      <SearchBox onActive={setSearching} />

      {!searching && (
        <>
          <h2 className="section">한꺼번에 준비할 때</h2>
          {list.error ? (
            <ErrorBox message={list.error} onRetry={list.retryable ? list.retry : undefined} />
          ) : !list.data ? (
            <Loading label="상황 목록을 불러오는 중" />
          ) : situations.length === 0 ? (
            <p className="hint">상황 목록을 준비하고 있어요.</p>
          ) : (
            <div className="cards">
              {situations.map((s) => (
                <Link key={s.id} className="card" href={`/situation/?id=${encodeURIComponent(s.id)}`}>
                  <strong>{s.name}</strong>
                  <span>{s.desc}</span>
                  <span className="count">{s.count}개 항목</span>
                </Link>
              ))}
            </div>
          )}

          <details className="more">
            <summary>가진 물건 여러 개를 한 번에 확인하기</summary>
            <label htmlFor="items" className="hint">
              쉼표나 줄바꿈으로 구분해 주세요 (최대 20개)
            </label>
            <textarea
              id="items"
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder="예: 넷플릭스, 쿠팡플레이, 컴포즈커피"
            />
            <div className="actions">
              <button className="btn" disabled={items.length === 0} onClick={() => router.push(receiptHref(items))}>
                영수증 뽑기
              </button>
            </div>
          </details>
        </>
      )}
      <Footer week={status?.week} />
    </>
  );
}
