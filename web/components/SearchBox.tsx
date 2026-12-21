"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { EmptyArt } from "@/components/Art";
import { ErrorBox, Loading } from "@/components/StateViews";
import { search } from "@/lib/api";
import { searchable } from "@/lib/query";
import { useDebounced } from "@/lib/useDebounced";
import { useLoad } from "@/lib/useLoad";

/** One box for products, categories, brands and situations, with the answer under it. */
type Example = { word: string; situation?: string };
// Two situations first (they open the checklist at once), then single things to search.
const EXAMPLES: Example[] = [
  { word: "자취 시작", situation: "living-alone" },
  { word: "캠핑 입문", situation: "camping-start" },
  { word: "강아지 사료" },
  { word: "배변패드" },
  { word: "하네스" },
  { word: "강아지 옷" },
];

export function SearchBox({ onActive }: { onActive?: (active: boolean) => void }) {
  const [text, setText] = useState("");
  const q = searchable(useDebounced(text, 250));
  const typing = searchable(text) !== q; // the box moved on, the answer has not caught up yet

  const { data, error, retryable, retry } = useLoad(() => (q ? search(q) : Promise.resolve(null)), q);

  // A link like /?q=냉장고 opens with the search already filled in.
  useEffect(() => {
    const initial = new URLSearchParams(window.location.search).get("q");
    if (initial) {
      setText(initial);
      onActive?.(searchable(initial) !== "");
    }
    // Only on first load.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function change(value: string) {
    setText(value);
    onActive?.(searchable(value) !== "");
    // Keep the address in step, so the result can be shared; no navigation happens.
    const next = value.trim() ? `?q=${encodeURIComponent(value.trim())}` : window.location.pathname;
    window.history.replaceState(null, "", next);
  }

  return (
    <section aria-label="검색">
      <label htmlFor="q" className="sr-only">
        물건, 카테고리, 브랜드 검색
      </label>
      <input
        id="q"
        className="searchbox"
        type="search"
        value={text}
        onChange={(e) => change(e.target.value)}
        placeholder="예: 자취 시작, 배변패드, 하네스"
        autoComplete="off"
        enterKeyHint="search"
      />

      {!q && !text.trim() && (
        <div className="suggest">
          <span className="hint">이런 걸 찾아보세요</span>
          {EXAMPLES.map((e) =>
            e.situation ? (
              <Link key={e.word} className="chip chip-situation" href={`/situation/?id=${encodeURIComponent(e.situation)}`}>
                <svg viewBox="0 0 64 64" aria-hidden="true">
                  <path d="M18 12h28v40l-4-3-5 3-5-3-5 3-5-3-4 3z" fill="currentColor" />
                  <path d="M24 22h16M24 30h16M24 38h10" stroke="var(--surface)" strokeWidth="4" strokeLinecap="round" />
                </svg>
                {e.word}
              </Link>
            ) : (
              <button key={e.word} type="button" className="chip" onClick={() => change(e.word)}>
                {e.word}
              </button>
            ),
          )}
        </div>
      )}

      <div aria-live="polite">
        {q && error && <ErrorBox message={error} onRetry={retryable ? retry : undefined} />}
        {q && !error && (!data || typing) && <Loading label="찾는 중" />}
        {q && !error && data && !typing && (
          <>
            {(data.situations ?? []).map((sit) => (
              <Link key={sit.id} className="hit situation-hit" href={`/situation/?id=${encodeURIComponent(sit.id)}`}>
                <span className="hit-tag">상황 체크리스트</span>
                <strong>{sit.name} 준비물</strong>
                <span className="hit-sub">
                  {sit.desc}, {sit.items}가지를 AI 추천으로 한 번에 보여 드려요
                </span>
              </Link>
            ))}
            {data.topic && (
              <Link className="hit situation-hit" href={`/situation/?topic=${encodeURIComponent(data.topic.word)}`}>
                <span className="hit-tag">주제 체크리스트</span>
                <strong>{data.topic.word} 준비물</strong>
                <span className="hit-sub">{data.topic.items}가지를 한 장에 모아 보여 드려요: {data.topic.names.join(", ")}</span>
              </Link>
            )}
            {data.categories.map((c) => (
              <Link key={c.key} className="hit" href={`/category/?key=${encodeURIComponent(c.key)}`}>
                <strong>{c.name}</strong>
                <span className="hit-sub">
                  {c.via === "question" ? "비슷한 질문으로 찾았어요, " : ""}순위 있는 브랜드 {c.brands.toLocaleString("ko-KR")}개
                </span>
                {c.leaders.length > 0 && (
                  <ol className="leaders">
                    {c.leaders.map((l) => (
                      <li key={l.rank}>
                        <span className="leader-rank">{l.rank}</span>
                        {l.name}
                      </li>
                    ))}
                  </ol>
                )}
              </Link>
            ))}
            {data.brands.length > 0 && (
              <div className="brandhits">
                <span className="hint">브랜드</span>
                {data.brands.map((b) => (
                  <Link key={b.id} className="chip" href={`/brand/?id=${encodeURIComponent(b.id)}`}>
                    {b.name}
                  </Link>
                ))}
              </div>
            )}
            {(data.situations ?? []).length === 0 && !data.topic && data.categories.length === 0 && data.brands.length === 0 && (
              <div className="empty" role="status">
                <EmptyArt className="empty-art" />
                <p className="hint">
                  {data.limited
                    ? "지금은 이름이 같은 것만 찾을 수 있어요. 조금 뒤에 다시 해 보시거나 다른 말로 검색해 보세요."
                    : "찾지 못했어요. 다른 말로 검색해 보세요. 예: 강아지 사료, 배변패드, 하네스."}
                </p>
              </div>
            )}
          </>
        )}
      </div>
    </section>
  );
}
