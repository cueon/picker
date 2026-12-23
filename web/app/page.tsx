"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { HeroArt } from "@/components/Art";
import { Footer } from "@/components/Footer";
import { SearchBox } from "@/components/SearchBox";
import { StartPlan } from "@/components/StartPlan";
import { TodayPick } from "@/components/TodayPick";
import { ErrorBox, Loading } from "@/components/StateViews";
import { type Abroad, type Status, getAbroad, getSituations, getStatus } from "@/lib/api";
import { evidenceText, examples, homeText } from "@/lib/abroad";
import { loadBought } from "@/lib/bought";
import { useLoad } from "@/lib/useLoad";

export default function Home() {
  const [searching, setSearching] = useState(false);
  const list = useLoad(getSituations, "situations");
  // 상태는 안내 문구에만 쓰므로, 못 받아도 화면을 막지 않는다.
  const status = useLoad<Status>(() => getStatus().catch(() => ({ ready: true })), "status").data;

  // 발견은 못 받아도 화면을 막지 않는다.
  const abroad = useLoad<Abroad | null>(() => getAbroad().catch(() => null), "abroad-home").data;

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
      <p className="lead">날짜를 정하면 살 것을 언제까지 챙길지 펼쳐서 캘린더에 넣어 드려요. 일정마다 그 주 AI 1위가 적혀요.</p>

      {abroad?.ready && (
        <a className="finding-card" href="/abroad/">
          <span className="finding-label">GenRank.com 데이터로 찾은 것</span>
          <strong>AI는 묻는 언어의 나라 브랜드를 많이 꼽아요</strong>
          <span>{homeText("한국어", "한국", abroad.summary.kr)}</span>
          <span>{homeText("일본어", "일본", abroad.summary.jp)}</span>
          <ul className="finding-evidence">
            {examples(abroad.rows, 4).map((r) => (
              <li key={r.key}>{evidenceText(r)}</li>
            ))}
          </ul>
          <span className="count">카테고리 전체를 나란히 보기</span>
        </a>
      )}

      {list.data && <StartPlan situations={situations} />}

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
          <a className="card quizcard" href="/abroad/">
            <strong>AI도 자국 브랜드를 밀까요</strong>
            <span>같은 물건을 한국어와 일본어로 물을 때 AI의 1위를 나란히 봐요</span>
            <span className="count">나라별 비교</span>
          </a>
          <h2 className="section">오늘 어디 가지?</h2>
          <p className="lead">동네를 고르면 지금 날씨에 맞춰 AI가 많이 꼽은 카페, 스터디카페, 캠핑장, 골프장을 보여 드려요.</p>
          <TodayPick />
          <p className="hint">
            <a href="/quiz/">오늘의 AI 맞히기</a>
          </p>
        </>
      )}
      <Footer week={status?.week} />
    </>
  );
}
