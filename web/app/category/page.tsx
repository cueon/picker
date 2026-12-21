"use client";

import { toPng } from "html-to-image";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useRef } from "react";
import { Footer } from "@/components/Footer";
import { ErrorBox, Loading } from "@/components/StateViews";
import { AgreementBadge } from "@/components/AgreementBadge";
import { RankNo } from "@/components/RankNo";
import { TrendMark } from "@/components/TrendMark";
import { forgetCategory, getCategory } from "@/lib/api";
import { isShoppable } from "@/lib/query";
import { shopHref } from "@/lib/shop";
import { useLoad } from "@/lib/useLoad";

function CategoryView() {
  const key = useSearchParams().get("key") ?? "";
  const paper = useRef<HTMLDivElement>(null);
  const { data, error, retryable, retry } = useLoad(() => getCategory(key), key);

  async function save() {
    if (!paper.current) return;
    const url = await toPng(paper.current, {
      pixelRatio: 2,
      backgroundColor: "#fffdf8",
      filter: (node) => !(node instanceof HTMLElement && node.classList.contains("shop")),
    });
    const a = document.createElement("a");
    a.href = url;
    a.download = `picklist-${key}.png`;
    a.click();
  }

  if (!key) return <ErrorBox message="카테고리를 찾지 못했어요." />;
  if (error) return <ErrorBox message={error} onRetry={retryable ? retry : undefined} />;
  if (!data) return <Loading label="순위를 불러오는 중" />;

  const shop = isShoppable(data.key);

  return (
    <>
      <div className="paper" ref={paper}>
        <h2>{data.name}</h2>
        <div className="sub">AI가 많이 추천한 순서, 기준 {data.week}</div>
        <hr className="rule" />

        {data.complete ? (
          data.picks.map((p) => {
            const agreement = data.agreement?.[p.brandId];
            return (
              <div className="pickblock" key={p.brandId}>
                <div className="row pick">
                  <span>
                    <RankNo rank={p.rank} />
                    <Link href={`/brand/?id=${encodeURIComponent(p.brandId)}`}>{p.name}</Link>{" "}
                    <TrendMark trend={p.trend} rank={p.rank} prevRank={p.prevRank} />
                  </span>
                  {shop && (
                    <a className="shop" href={shopHref(p.name, data.name)} target="_blank" rel="noopener noreferrer">
                      사러 가기 ↗
                    </a>
                  )}
                </div>
                {agreement && data.ais && <AgreementBadge ais={data.ais} agreement={agreement} />}
              </div>
            );
          })
        ) : (
          <>
            {data.leaders.map((l) => (
              <div className="row" key={l.rank}>
                <span>
                  <RankNo rank={l.rank} />
                  {l.name}
                </span>
              </div>
            ))}
            <p className="note">전체 순위는 지금 불러올 수 없어서 상위 3개만 보여 드려요.</p>
          </>
        )}

        <hr className="rule" />
        <div className="row total">
          <span>순위가 있는 브랜드</span>
          <span>{data.brands.toLocaleString("ko-KR")}개</span>
        </div>
        <div className="source">출처: GenRank.com</div>
      </div>

      <div className="actions">
        {data.complete ? (
          <button className="btn" onClick={save}>
            이미지로 저장
          </button>
        ) : (
          <button
            className="btn"
            onClick={() => {
              forgetCategory(key);
              retry();
            }}
          >
            전체 순위 다시 불러오기
          </button>
        )}
        <Link className="btn ghost" href="/">
          다시 검색하기
        </Link>
      </div>
      {data.ais && data.ais.length > 0 && (
        <p className="hint">
          점은 AI 서비스예요. 켜진 점은 그 서비스가 이 브랜드를 추천했다는 뜻이고, 점에 대면 횟수가 나와요(
          {data.ais.map((a) => a.label).join(", ")}).
        </p>
      )}
      <p className="hint">
        {data.complete ? `상위 ${data.picks.length}개만 보여 드려요. ` : ""}
        {data.prevWeek ? `▲▼는 ${data.prevWeek} 대비 순위 변화예요. ` : ""}
        브랜드 이름을 누르면 그 브랜드가 오른 다른 카테고리도 볼 수 있어요.
      </p>
      <Footer week={data.week} />
    </>
  );
}

export default function CategoryPage() {
  return (
    <Suspense fallback={<Loading label="불러오는 중" />}>
      <CategoryView />
    </Suspense>
  );
}
