"use client";

import Link from "next/link";
import { Footer } from "@/components/Footer";
import { ErrorBox, Loading } from "@/components/StateViews";
import { type AbroadPick, getAbroad } from "@/lib/api";
import { homeText, originText } from "@/lib/abroad";
import { genRankHref } from "@/lib/route";
import { useLoad } from "@/lib/useLoad";

function Picks({ picks, home }: { picks: AbroadPick[]; home: "KR" | "JP" }) {
  return (
    <ol className="abroad-picks">
      {picks.map((p) => (
        <li key={p.rank + p.name} className={p.origin === home ? "home" : ""}>
          <span className="abroad-name">{p.name}</span>
          {p.origin && <span className="abroad-origin">{originText(p.origin)}</span>}
        </li>
      ))}
    </ol>
  );
}

export default function AbroadPage() {
  const { data, error, retryable, retry } = useLoad(getAbroad, "abroad");
  if (error) return <ErrorBox message={error} onRetry={retryable ? retry : undefined} />;
  if (!data) return <Loading label="나라별 순위를 불러오는 중" />;

  return (
    <>
      <h1>
        AI도 <span className="accent">자국 브랜드</span>를 밀까요
      </h1>
      <p className="lead">같은 물건을 한국어로 물을 때와 일본어로 물을 때 AI 서비스가 꼽는 브랜드를 나란히 놓았어요.</p>

      {!data.ready ? (
        <p className="hint" role="status">
          일본어 순위를 모으는 중이에요. 몇 분 뒤에 다시 와 주세요.
        </p>
      ) : (
        <>
          <div className="favorite">
            <div className="favorite-label">카테고리마다 1위를 비교했어요</div>
            <div className="favorite-main">{homeText("한국어", "한국", data.summary.kr)}</div>
            <div className="favorite-main">{homeText("일본어", "일본", data.summary.jp)}</div>
            <div className="favorite-rest">
              국적은 Picker가 직접 적은 표로 정했고, 표에 없는 브랜드는 세지 않았어요. 한국은 {data.krWeek} 주, 일본은 {data.jpWeeks.join(", ")} 주 기준이고 집계 방법도 달라서, 순위를 그대로 견주는 것이 아니라 각 나라 AI가 꼽은 1위가 어느 나라 브랜드인지를 봐요.
            </div>
          </div>

          <div className="abroad-grid">
            {data.rows.map((r) => (
              <section className="abroad-row" key={r.key}>
                <h2>
                  {r.label}{" "}
                  <a className="srclink" href={genRankHref(r.key)} target="_blank" rel="noopener noreferrer">
                    GenRank.com ↗
                  </a>
                </h2>
                <div className="abroad-cols">
                  <div>
                    <div className="abroad-head">한국어로 물으면</div>
                    <Picks picks={r.kr} home="KR" />
                  </div>
                  <div>
                    <div className="abroad-head">일본어로 물으면</div>
                    <Picks picks={r.jp} home="JP" />
                  </div>
                </div>
              </section>
            ))}
          </div>
        </>
      )}

      <div className="actions">
        <Link className="btn ghost" href="/">
          날짜로 준비 일정 만들기
        </Link>
      </div>
      <p className="hint">
        이 차이를 쓸 곳: <Link href="/situation/japan-trip/">일본 여행 쇼핑</Link>은 항목마다 일본어 AI의 1위를 한국어 1위와 나란히 보여 줍니다.
      </p>
      <p className="hint">순위는 AI가 많이 추천한 정도이며 제품의 품질이나 판매 순위가 아닙니다. 가격과 후기는 쇼핑몰에서 확인해 주세요.</p>
      <Footer week={data.krWeek} />
    </>
  );
}
