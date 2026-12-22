"use client";

import type { SituationItem } from "@/lib/api";
import { calendarPath, dayRange, dayText, leadText, plan, todayLocal } from "@/lib/schedule";

type Props = {
  id: string;
  anchor: string;
  items: SituationItem[];
  day: string;
  onDay: (day: string) => void;
};

// 날짜를 하나 정하면 항목마다 언제까지 챙길지 펼치고, 그 일정을 캘린더 파일로 내려받거나 구독하게 한다.
export function DatePlan({ id, anchor, items, day, onDay }: Props) {
  const { min, max } = dayRange(todayLocal());
  const stops = day ? plan(items, day) : [];
  const path = day ? calendarPath(id, day) : "";
  return (
    <section className="dateplan" aria-labelledby="dateplan-title">
      <h3 id="dateplan-title" className="dateplan-title">
        날짜만 정하면 살 것이 캘린더에 들어가요
      </h3>
      <p className="dateplan-lead">항목마다 언제까지 챙기면 좋은지 날짜로 펼치고, 그날의 AI 추천 1위를 일정 메모에 적어 드려요.</p>
      <label className="dateplan-field">
        <span>{anchor}</span>
        <input type="date" value={day} min={min} max={max} onChange={(e) => onDay(e.target.value)} />
      </label>

      {day && (
        <>
          <ol className="dateplan-list">
            {stops.map((s) => (
              <li key={s.day}>
                <div className="dateplan-day">
                  {dayText(s.day)} <span>{leadText(anchor, s.lead)}</span>
                </div>
                <div className="dateplan-what">
                  {s.items.map((i) => (i.found && i.picks.length > 0 ? `${i.label}: ${i.picks[0].name}` : i.label)).join(" / ")}
                </div>
              </li>
            ))}
          </ol>
          <div className="actions">
            <a className="btn" href={path}>
              캘린더에 넣기
            </a>
            <a className="btn ghost" href={`webcal://${window.location.host}${path}`}>
              구독하기
            </a>
          </div>
          <p className="hint">
            구독하면 캘린더 앱이 주기적으로 새로 받아서, 일정 메모의 AI 추천이 그 주 순위로 바뀌어요. 챙길 시점은 배송과 설치에 걸리는
            시간을 생각해 Picker가 정한 권장값이고, GenRank.com이 말하는 것이 아니에요.
          </p>
        </>
      )}
    </section>
  );
}
