"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useRef, useState } from "react";
import { Footer } from "@/components/Footer";
import { ErrorBox, Loading } from "@/components/StateViews";
import { AgreementBadge } from "@/components/AgreementBadge";
import { ConsensusCard } from "@/components/ConsensusCard";
import { RankNo } from "@/components/RankNo";
import { TrendMark } from "@/components/TrendMark";
import { changeText, getSituation, getTopic } from "@/lib/api";
import { highlightText } from "@/lib/agreement";
import { originText } from "@/lib/abroad";
import { favoriteText } from "@/lib/favorite";
import { shopHref } from "@/lib/shop";
import { useLoad } from "@/lib/useLoad";
import { hasConsensus, shareText } from "@/lib/consensus";
import { countBought, loadBought, saveBought, toggleBought } from "@/lib/bought";
import { loadSeen, saveSeen, turnover, type Turnover } from "@/lib/seen";
import { genRankHref, pathSegment } from "@/lib/route";
import { DatePlan } from "@/components/DatePlan";
import { dayText, loadDay, saveDay, shiftDay, todayLocal } from "@/lib/schedule";
import { saveReceiptImage } from "@/lib/saveImage";
import { shareElementImage } from "@/lib/share";

function SituationView() {
  const params = useSearchParams();
  const id = params.get("id") || pathSegment("situation");
  const topic = params.get("topic") ?? ""; // a checklist made on the spot for a searched word
  const paper = useRef<HTMLDivElement>(null);
  const { data, error, retryable, retry } = useLoad(() => (topic ? getTopic(topic) : getSituation(id)), topic || id);

  // 샀다고 표시한 항목. 이 브라우저에만 저장해서 다음에 열어도 이어서 볼 수 있다.
  const listKey = topic ? `topic:${topic}` : id;
  const [bought, setBought] = useState<string[]>([]);
  useEffect(() => setBought(loadBought(listKey)), [listKey]);
  function toggle(label: string) {
    const next = toggleBought(bought, label);
    setBought(next);
    saveBought(listKey, next);
  }

  // 상황의 기준일(입주일 등). 정해 두면 항목마다 언제까지 챙길지 날짜로 나오고, 이 브라우저에 저장된다.
  const [day, setDay] = useState("");
  useEffect(() => setDay(topic ? "" : loadDay(id, todayLocal())), [id, topic]);
  function chooseDay(next: string) {
    setDay(next);
    saveDay(id, next);
  }

  // 지난번에 열었을 때와 비교해 1위가 바뀐 항목. 주가 바뀐 뒤 다시 열었을 때만 나온다.
  const [since, setSince] = useState<{ week: string; list: Turnover[] }>({ week: "", list: [] });
  useEffect(() => {
    if (!data || data.items.length === 0 || !listKey) return;
    const tops: Record<string, string> = {};
    for (const it of data.items) if (it.found && it.picks.length > 0) tops[it.label] = it.picks[0].name;
    const prev = loadSeen(listKey);
    setSince({ week: prev?.week ?? "", list: turnover(prev, { week: data.week, tops }) });
    if (!prev || prev.week !== data.week) saveSeen(listKey, { week: data.week, tops });
  }, [data, listKey]);

  const card = useRef<HTMLDivElement>(null);
  const [note, setNote] = useState("");
  const [sharing, setSharing] = useState(false);

  async function save() {
    if (paper.current) await saveReceiptImage(paper.current, `picker-${id}.png`);
  }

  async function share() {
    if (!card.current || !data) return;
    setSharing(true);
    setNote("");
    try {
      const result = await shareElementImage(card.current, `picker-${id}-consensus.png`, {
        title: `${data.name} 준비물, AI 합의 영수증`,
        text: shareText(data.name, data),
        url: window.location.href,
      });
      if (result === "downloaded") setNote("이미지를 저장했어요. 올릴 곳에 붙여 주세요.");
    } catch (e) {
      setNote(e instanceof Error ? e.message : "공유하지 못했어요. 다시 시도해 주세요.");
    } finally {
      setSharing(false);
    }
  }

  if (!id && !topic) return <ErrorBox message="상황을 찾지 못했어요." />;
  if (error) return <ErrorBox message={error} onRetry={retryable ? retry : undefined} />;
  if (!data) return <Loading label={topic ? "체크리스트를 만드는 중" : "목록을 만드는 중"} />;

  return (
    <>
      {data.anchor && <DatePlan id={id} anchor={data.anchor} items={data.items} day={day} onDay={chooseDay} />}
      <div className="paper" ref={paper}>
        <h2>{data.name} 준비물</h2>
        <div className="sub">AI 추천, 기준 {data.week}</div>
        <div className="progress" role="status">
          {(() => {
            const done = countBought(bought, data.items.map((i) => i.label));
            return done > 0 ? (
              <>
                샀어요 {done}/{data.items.length}
                <button type="button" className="linkbtn" onClick={() => { setBought([]); saveBought(listKey, []); }}>
                  모두 지우기
                </button>
              </>
            ) : (
              "산 항목은 체크해 두세요. 이 브라우저에 저장되고, 다음 주에 다시 열면 바뀐 1위도 알려 드려요."
            );
          })()}
        </div>

        {data.favorites.length > 0 && (
          <div className="favorite">
            <div className="favorite-label">{data.topic ? "이 주제에서" : "이 상황에서"} AI가 가장 자주 추천한 브랜드</div>
            <div className="favorite-main">{favoriteText(data.favorites[0], data.found)}</div>
            {data.favorites.length > 1 && (
              <div className="favorite-rest">
                {data.favorites.slice(1).map((f) => favoriteText(f, data.found)).join(" / ")}
              </div>
            )}
          </div>
        )}

        {since.list.length > 0 && (
          <div className="consensus">
            <div className="consensus-block">
              <div className="consensus-title">지난번(기준 {since.week})에 보신 뒤 1위가 바뀐 항목</div>
              <ul>
                {since.list.map((t) => (
                  <li key={t.item}>
                    {t.item}: {t.from}에서 {t.to}로
                  </li>
                ))}
              </ul>
            </div>
          </div>
        )}

        {(data.changes ?? []).length > 0 && (
          <div className="consensus">
            <div className="consensus-block">
              <div className="consensus-title">이번 주 달라진 것</div>
              <ul>
                {(data.changes ?? []).map((c) => (
                  <li key={c.item + c.name}>
                    {c.item} {c.name}: {changeText(c)}
                  </li>
                ))}
              </ul>
            </div>
          </div>
        )}

        {data.topic && data.items.some((i) => i.found && i.picks.length > 0) && (
          <div className="consensus">
            <div className="consensus-block">
              <div className="consensus-title">카테고리별 AI 1위</div>
              <ul>
                {data.items
                  .filter((i) => i.found && i.picks.length > 0)
                  .map((i) => (
                    <li key={i.label}>
                      {i.label}: {i.picks[0].name}
                    </li>
                  ))}
              </ul>
            </div>
          </div>
        )}

        {(data.unanimous.length > 0 || data.split.length > 0) && (
          <div className="consensus">
            {data.unanimous.length > 0 && (
              <div className="consensus-block unanimous">
                <div className="consensus-title">AI가 만장일치로 추천해요</div>
                <ul>
                  {data.unanimous.map((h) => (
                    <li key={h.item + h.brandId}>{highlightText(h)}</li>
                  ))}
                </ul>
              </div>
            )}
            {data.split.length > 0 && (
              <div className="consensus-block split">
                <div className="consensus-title">AI끼리 의견이 갈려요</div>
                <ul>
                  {data.split.map((h) => (
                    <li key={h.item + h.brandId}>{highlightText(h)}</li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}

        {data.market === "ja" && (
          <p className="market-note">
            같은 물건을 한국어와 일본어로 물어 본 GenRank.com 순위를 항목마다 나란히 놓았어요. 일본어 1위는 일본 현지 AI가 꼽는 것에 가깝고,
            한국어 1위와 다르면 일본에서 살펴볼 이유가 됩니다. 가격이 더 싼지는 말해 주지 않아요.
          </p>
        )}
        <hr className="rule" />
        {data.items.map((item) => (
          <div className="item" key={item.label}>
            <div className={`item-title${bought.includes(item.label) ? " done" : ""}`}>
              <label className="bought">
                <input type="checkbox" checked={bought.includes(item.label)} onChange={() => toggle(item.label)} />
                <span>{item.label}</span>
              </label>
              {day && data.anchor && <span className="due">{dayText(shiftDay(day, -(item.lead ?? 0)))}까지</span>}
              {item.category && (
                <a className="srclink" href={genRankHref(item.category)} target="_blank" rel="noopener noreferrer">
                  GenRank.com ↗
                </a>
              )}
            </div>
            {item.asked && item.asked.length > 0 && <div className="asked">AI에게 이렇게 물었어요: “{item.asked[0]}”</div>}
            {item.found ? (
              item.picks.map((p) => (
                <div className="pickblock" key={p.brandId}>
                  <div className="row pick">
                    <span>
                      <RankNo rank={p.rank} />
                      <Link href={`/brand/?id=${encodeURIComponent(p.brandId)}`}>{p.name}</Link>{" "}
                      <TrendMark trend={p.trend} rank={p.rank} prevRank={p.prevRank} />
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
                  {item.agreement?.[p.brandId] && data.ais && (
                    <AgreementBadge ais={data.ais} agreement={item.agreement[p.brandId]} compact />
                  )}
                </div>
              ))
            ) : (
              <div className="note">이번 주 순위 데이터가 없어요</div>
            )}
            {item.japanese && item.japanese.length > 0 && (
              <div className="jp-answer">
                <div className="jp-label">일본어로 물으면{item.japaneseWeek ? ` (기준 ${item.japaneseWeek})` : ""}</div>
                {item.japanese.map((p) => (
                  <div className="row pick" key={p.rank + p.name}>
                    <span>
                      <RankNo rank={p.rank} />
                      {p.name}
                      {p.origin && <span className="origin">{originText(p.origin)} 브랜드</span>}
                    </span>
                  </div>
                ))}
              </div>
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
        {hasConsensus(data) && (
          <button className="btn" onClick={share} disabled={sharing}>
            {sharing ? "만드는 중" : "AI 합의 영수증 공유"}
          </button>
        )}
        <button className={hasConsensus(data) ? "btn ghost" : "btn"} onClick={save}>
          전체 목록 저장
        </button>
        <Link className="btn ghost" href="/">
          {data.topic ? "다시 검색하기" : "다른 상황 보기"}
        </Link>
      </div>
      {note && (
        <p className="hint" role="status">
          {note}
        </p>
      )}
      {hasConsensus(data) && (
        <ConsensusCard
          cardRef={card}
          name={data.name}
          week={data.week}
          host={window.location.host}
          ais={data.ais ?? []}
          unanimous={data.unanimous}
          split={data.split}
        />
      )}
      {data.topic && (
        <p className="hint">
          {data.basis === "nearest"
            ? `"${data.name}"와 딱 맞는 카테고리는 찾지 못해서, 가장 가까운 카테고리를 모았어요. `
            : data.basis === "questions"
            ? `AI에게 던진 질문 중 "${data.name}" 관련 질문의 카테고리를 모았어요. `
            : `"${data.name}"와 관련된 물건을 검색어로 즉석에서 골랐어요. `}
          미리 정해 둔 상황이 아니라서 항목이 다를 수 있어요.
        </p>
      )}
      {!data.agreementReady && (
        <p className="hint" role="status">
          AI별 추천 정보를 모으는 중이에요. 잠시 뒤에 새로고침하면 만장일치와 의견이 갈리는 브랜드가 나와요.
        </p>
      )}
      <p className="hint">
        {data.prevWeek
          ? `▲▼는 ${data.prevWeek} 대비 순위 변화예요. `
          : "순위 변화는 다음 주 수집부터 보여 드려요. "}
        가격과 후기는 쇼핑몰에서 확인해 주세요. 브랜드 이름을 누르면 그 브랜드의 명함을 볼 수 있어요.
      </p>
      <Footer week={data.week} />
    </>
  );
}

export default function SituationPage() {
  return (
    <Suspense fallback={<Loading label="불러오는 중" />}>
      <SituationView />
    </Suspense>
  );
}
