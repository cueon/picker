"use client";

import { useEffect, useState } from "react";
import { PlaceView } from "@/components/PlaceView";
import { ErrorBox, Loading } from "@/components/StateViews";
import { getPlaces } from "@/lib/api";
import { eulReul } from "@/lib/josa";
import { nearest } from "@/lib/nearest";
import { useLoad } from "@/lib/useLoad";

const KEY = "picker-region";
const FAR_KM = 30;

/** 동네를 고르거나 내 위치로 찾으면, 그 동네의 날씨에 맞는 AI 추천 장소를 보여 준다. */
export function TodayPick() {
  const list = useLoad(getPlaces, "places");
  const [slug, setSlug] = useState("");
  const [note, setNote] = useState("");
  const regions = list.data?.regions ?? [];

  useEffect(() => {
    if (regions.length === 0) return;
    let saved = "";
    try {
      saved = localStorage.getItem(KEY) ?? "";
    } catch {
      // 저장을 못 해도 쓸 수 있다.
    }
    setSlug((cur) => (regions.some((r) => r.slug === cur) ? cur : regions.some((r) => r.slug === saved) ? saved : regions[0].slug));
    // regions 가 바뀌는 때는 목록을 새로 받았을 때뿐이다.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [list.data]);

  function choose(next: string) {
    setSlug(next);
    setNote("");
    try {
      localStorage.setItem(KEY, next);
    } catch {
      // 저장을 못 해도 쓸 수 있다.
    }
  }

  function locate() {
    if (!navigator.geolocation) {
      setNote("이 브라우저는 위치를 알려 주지 않아요. 목록에서 골라 주세요.");
      return;
    }
    setNote("내 위치를 찾는 중");
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        const got = nearest({ lat: pos.coords.latitude, lon: pos.coords.longitude }, regions);
        if (!got) return;
        choose(got.item.slug);
        setNote(
          got.km > FAR_KM
            ? `가까운 곳에 준비된 동네가 없어서 ${Math.round(got.km)}km 떨어진 ${eulReul(got.item.name)} 보여 드려요.`
            : `가장 가까운 ${eulReul(got.item.name)} 골랐어요. 내 위치는 이 브라우저 안에서만 쓰고 서버로 보내지 않아요.`,
        );
      },
      () => setNote("위치를 가져오지 못했어요. 목록에서 골라 주세요."),
      { timeout: 10_000, maximumAge: 10 * 60_000 },
    );
  }

  if (list.error) return <ErrorBox message={list.error} onRetry={list.retryable ? list.retry : undefined} />;
  if (!list.data) return <Loading label="동네 목록을 불러오는 중" />;
  if (regions.length === 0) {
    return <p className="hint">동네별 추천을 처음 모으는 중이에요. 몇 시간 뒤에 다시 와 주세요.</p>;
  }

  return (
    <section className="today" aria-label="오늘 갈 곳">
      <div className="today-bar">
        <label className="today-pick">
          <span>동네</span>
          <select value={slug} onChange={(e) => choose(e.target.value)}>
            {regions.map((r) => (
              <option key={r.slug} value={r.slug}>
                {r.name}
              </option>
            ))}
          </select>
        </label>
        <button type="button" className="btn locate" onClick={locate}>
          내 위치로 찾기
        </button>
      </div>
      {note && (
        <p className="hint" role="status">
          {note}
        </p>
      )}
      {slug && <PlaceView slug={slug} />}
    </section>
  );
}
