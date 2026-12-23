"use client";

import { useEffect, useState } from "react";
import { getSituation, type SituationSummary } from "@/lib/api";
import { dayRange, dayText, daysUntil, loadDay, nextStop, plan, saveDay, todayLocal } from "@/lib/schedule";

type Upcoming = { id: string; name: string; anchor: string; day: string; left: number; stopDay: string; what: string };

// 첫 화면에서 바로 날짜를 정하고, 이미 정해 둔 날짜가 있으면 "며칠 남았고 지금 뭘 챙길지"를 보여 준다.
export function StartPlan({ situations }: { situations: SituationSummary[] }) {
  const withDay = situations.filter((s) => s.anchor);
  const [id, setId] = useState("");
  const [day, setDay] = useState("");
  const [upcoming, setUpcoming] = useState<Upcoming[]>([]);
  const today = todayLocal();
  const { min, max } = dayRange(today);

  useEffect(() => {
    if (withDay.length > 0 && !id) setId(withDay[0].id);
  }, [withDay, id]);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      const out: Upcoming[] = [];
      for (const s of withDay) {
        const saved = loadDay(s.id, today);
        if (!saved) continue;
        try {
          const res = await getSituation(s.id);
          const stop = nextStop(plan(res.items, saved), today);
          out.push({
            id: s.id, name: s.name, anchor: s.anchor ?? "", day: saved, left: daysUntil(saved, today),
            stopDay: stop?.day ?? "",
            what: stop ? stop.items.map((i) => (i.found && i.picks.length > 0 ? `${i.label}: ${i.picks[0].name}` : i.label)).join(" / ") : "",
          });
        } catch {
          // 일정 요약을 못 받아도 날짜 정하기는 그대로 쓸 수 있다.
        }
      }
      if (!cancelled) setUpcoming(out);
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [situations]);

  if (withDay.length === 0) return null;
  const anchor = withDay.find((s) => s.id === id)?.anchor ?? "";

  function go(e: React.FormEvent) {
    e.preventDefault();
    if (!id || !day) return;
    saveDay(id, day);
    window.location.href = `/situation/${encodeURIComponent(id)}/`;
  }

  return (
    <section className="startplan" aria-label="날짜 정하기">
      {upcoming.length > 0 && (
        <ul className="startplan-next">
          {upcoming.map((u) => (
            <li key={u.id}>
              <a href={`/situation/${encodeURIComponent(u.id)}/`}>
                <strong>
                  {u.name}: {u.anchor}까지 {u.left > 0 ? `${u.left}일` : u.left === 0 ? "오늘" : `${-u.left}일 지났어요`}
                </strong>
                {u.what && (
                  <span>
                    {u.stopDay === today ? "오늘" : dayText(u.stopDay)} 챙길 것, {u.what}
                  </span>
                )}
              </a>
            </li>
          ))}
        </ul>
      )}
      <form className="startplan-form" onSubmit={go}>
        <label>
          <span>어떤 날인가요</span>
          <select value={id} onChange={(e) => setId(e.target.value)}>
            {withDay.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          <span>{anchor}</span>
          <input type="date" value={day} min={min} max={max} onChange={(e) => setDay(e.target.value)} required />
        </label>
        <button className="btn" type="submit" disabled={!day}>
          일정 만들기
        </button>
      </form>
    </section>
  );
}
