"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { HeroArt } from "@/components/Art";
import { Footer } from "@/components/Footer";
import { SearchBox } from "@/components/SearchBox";
import { ErrorBox, Loading } from "@/components/StateViews";
import { type Status, getSituations, getStatus } from "@/lib/api";
import { loadBought } from "@/lib/bought";
import { useLoad } from "@/lib/useLoad";

export default function Home() {
  const [searching, setSearching] = useState(false);
  const list = useLoad(getSituations, "situations");
  // 상태는 안내 문구에만 쓰므로, 못 받아도 화면을 막지 않는다.
  const status = useLoad<Status>(() => getStatus().catch(() => ({ ready: true })), "status").data;

  const situations = list.data?.situations ?? [];

  // 이전에 샀다고 표시한 개수. 이 브라우저에 저장된 것만 읽는다.
  const [done, setDone] = useState<Record<string, number>>({});
  useEffect(() => {
    const m: Record<string, number> = {};
    for (const s of list.data?.situations ?? []) {
      const n = Math.min(loadBought(s.id).length, s.count);
      if (n > 0) m[s.id] = n;
    }
    setDone(m);
  }, [list.data]);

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
      <p className="lead">
        상황을 말로 적어 보세요. 미리 만들어 두지 않은 상황도, AI가 실제로 받은 질문에서 체크리스트를 만들어 AI가 많이 추천한 브랜드를 보여 드려요.
      </p>
      <p className="hint moment">
        다음 주에 이사하거나 자취를 시작하는 사람이, 사야 할 것을 한 번에 정리하고 브랜드 고민을 끝내고 싶을 때 쓰세요.
      </p>

      {status && !status.ready && (
        <p className="hint" role="status">
          순위 데이터를 처음 모으는 중이에요. 몇 분 뒤에 다시 와 주세요.
        </p>
      )}

      <SearchBox onActive={setSearching} />

      {!searching && (
        <>
          <a className="card quizcard" href="/quiz/">
            <strong>오늘의 AI 맞히기</strong>
            <span>두 브랜드 중 AI가 더 많이 추천한 쪽은? 매일 같은 5문제</span>
            <span className="count">1분이면 풀어요</span>
          </a>
          <h2 className="section">상황에 맞게 준비할 때</h2>
          {list.error ? (
            <ErrorBox message={list.error} onRetry={list.retryable ? list.retry : undefined} />
          ) : !list.data ? (
            <Loading label="상황 목록을 불러오는 중" />
          ) : situations.length === 0 ? (
            <p className="hint">상황 목록을 준비하고 있어요.</p>
          ) : (
            <div className="cards">
              {situations.map((s) => (
                <a key={s.id} className="card" href={`/situation/${encodeURIComponent(s.id)}/`}>
                  <strong>{s.name}</strong>
                  <span>{s.desc}</span>
                  <span className="count">
                    {s.count}개 항목{done[s.id] ? `, ${done[s.id]}개 샀어요` : ""}
                  </span>
                </a>
              ))}
            </div>
          )}
        </>
      )}
      <Footer week={status?.week} />
    </>
  );
}
