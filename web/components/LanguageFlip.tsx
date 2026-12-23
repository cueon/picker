"use client";

import { useState } from "react";
import { examples, flipNote, originText } from "@/lib/abroad";
import type { AbroadPick, AbroadRow } from "@/lib/api";

type Lang = "kr" | "jp";

const WORD: Record<Lang, string> = { kr: "한국어", jp: "일본어" };

function Picks({ picks }: { picks: AbroadPick[] }) {
  return (
    <ol className="flip-picks">
      {picks.map((p) => (
        <li key={p.rank + p.name} className={p.rank === 1 ? "first" : undefined}>
          <span className="flip-rank">{p.rank}위</span>
          <span className="flip-name">{p.name}</span>
          {p.origin && <span className="origin">{originText(p.origin)} 브랜드</span>}
        </li>
      ))}
    </ol>
  );
}

/** 카테고리를 고르고 묻는 말을 바꿔 보면 AI의 1위가 어떻게 달라지는지 직접 눌러 보는 화면. */
export function LanguageFlip({ rows }: { rows: AbroadRow[] }) {
  const usable = rows.filter((r) => r.kr.length > 0 && r.jp.length > 0);
  const [key, setKey] = useState(() => examples(rows, 1)[0]?.key ?? "");
  const [lang, setLang] = useState<Lang>("kr");
  const row = usable.find((r) => r.key === key) ?? usable[0];
  if (!row) return null;
  const note = flipNote(row);
  return (
    <section className="flip" aria-label="언어를 바꿔 보는 AI의 1위">
      <div className="flip-cats" role="group" aria-label="물건 고르기">
        {usable.map((r) => (
          <button key={r.key} type="button" className="chip" aria-pressed={r.key === row.key} onClick={() => setKey(r.key)}>
            {r.label}
          </button>
        ))}
      </div>
      <div className="flip-lang" role="group" aria-label="묻는 말 고르기">
        {(["kr", "jp"] as Lang[]).map((l) => (
          <button key={l} type="button" className="seg" aria-pressed={lang === l} onClick={() => setLang(l)}>
            {WORD[l]}로 물으면
          </button>
        ))}
      </div>
      <Picks picks={row[lang]} />
      {note && <p className="flip-note">{note}</p>}
      <p className="flip-src">
        출처: GenRank.com. 한국어 기준 {row.krWeek ?? ""}, 일본어 기준 {row.jpWeek ?? ""}. 측정 주와 집계 방법이 달라 순위를 그대로 견주지 않고 1위가 어느 나라 브랜드인지를 봐요.{" "}
        <a href="/abroad/">모든 물건 나란히 보기</a>
      </p>
    </section>
  );
}
