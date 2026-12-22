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
        입주일이나 입학일을 정하면, 살 것을 언제까지 챙길지 날짜로 펼쳐 휴대폰 캘린더에 넣어 드려요. 일정마다 그 주 AI가 가장 많이 추천한 브랜드가 적혀요.
      </p>
      <p className="hint moment">
        입주일, 입학일, 첫 캠핑 날처럼 정해진 날이 있는 사람이, 언제 뭘 사야 하는지 알림으로 받아 두고 싶을 때 쓰세요. 물건이나 상황을 말로 검색해도 돼요.
      </p>

      {status && !status.ready && (
        <p className="hint" role="status">
          순위 데이터를 처음 모으는 중이에요. 몇 분 뒤에 다시 와 주세요.
        </p>
      )}

      <SearchBox onActive={setSearching} />

      {!searching && (
        <>
          <h2 className="section">날짜를 정하고 캘린더에 넣기</h2>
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
                    {s.anchor ? `${s.anchor}을 정하면 일정으로, ` : ""}
                    {s.count}개 항목{done[s.id] ? `, ${done[s.id]}개 샀어요` : ""}
                  </span>
                </a>
              ))}
            </div>
          )}
          <a className="card quizcard" href="/quiz/">
            <strong>오늘의 AI 맞히기</strong>
            <span>두 브랜드 중 AI가 더 많이 추천한 쪽은? 매일 같은 5문제</span>
            <span className="count">1분이면 풀어요</span>
          </a>
        </>
      )}
      <Footer week={status?.week} />
    </>
  );
}
