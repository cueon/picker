"use client";

import { ErrorBox, Loading } from "@/components/StateViews";
import { getPlacesOf, type PlaceBoard, type PlaceKind, type Venue } from "@/lib/api";
import { genRankHref } from "@/lib/route";
import { useLoad } from "@/lib/useLoad";
import { fetchWeather, judge, orderKinds, type Weather } from "@/lib/weather";

const SHOWN = 5;

const naverMap = (region: string, name: string) => `https://map.naver.com/p/search/${encodeURIComponent(`${region} ${name}`)}`;

function Dots({ now, asked }: { now: number; asked: number }) {
  return (
    <span className="dots" aria-hidden="true">
      {Array.from({ length: asked }, (_, i) => (
        <span key={i} className={i < now ? "on" : ""} />
      ))}
    </span>
  );
}

function VenueRow({ v, board, region }: { v: Venue; board: PlaceBoard; region: string }) {
  return (
    <li className="venue">
      <div className="venue-head">
        <span className="venue-name">{v.name}</span>
        {board.asked > 0 && <Dots now={v.now} asked={board.asked} />}
      </div>
      <div className="venue-line">
        이번 주 AI {board.asked}곳 중 {v.now}곳이 꼽았어요
        {v.trials > 0 ? `, 최근 4주 ${v.trials}번 중 ${v.mentions}번 언급` : ""}
      </div>
      <a className="shop" href={naverMap(region, v.name)} target="_blank" rel="noopener noreferrer">
        지도에서 찾기 ↗
      </a>
    </li>
  );
}

function Kind({ kind, board, region }: { kind: PlaceKind; board: PlaceBoard; region: string }) {
  return (
    <section className="kind">
      <h3>
        {kind.label} <span className="tag">{kind.indoor ? "실내" : "야외"}</span>
      </h3>
      {board.question && <div className="asked">AI에게 이렇게 물었어요: “{board.question}”</div>}
      <ol className="venues">
        {board.venues.slice(0, SHOWN).map((v) => (
          <VenueRow key={v.name} v={v} board={board} region={region} />
        ))}
      </ol>
      <a className="srclink" href={genRankHref(kind.key)} target="_blank" rel="noopener noreferrer">
        GenRank.com에서 이 카테고리 보기{board.week ? `, 측정 ${board.week}` : ""} ↗
      </a>
    </section>
  );
}

/**
 * 한 지역의 지금 날씨와, 그 날씨에 맞는 쪽을 먼저 세운 AI 추천 장소.
 * 날씨는 지역의 중심 좌표로 이 브라우저에서 바로 읽고, 내 위치는 쓰지 않는다.
 */
export function PlaceView({ slug, heading = false }: { slug: string; heading?: boolean }) {
  const places = useLoad(() => getPlacesOf(slug), `place:${slug}`);
  const lat = places.data?.region.lat;
  const lon = places.data?.region.lon;
  const weather = useLoad<Weather | null>(
    () => (lat !== undefined && lon !== undefined ? fetchWeather(lat, lon) : Promise.resolve(null)),
    `weather:${slug}:${lat ?? ""}`,
  );

  if (places.error) return <ErrorBox message={places.error} onRetry={places.retryable ? places.retry : undefined} />;
  if (!places.data) return <Loading label="동네 추천을 불러오는 중" />;

  const { region, boards } = places.data;
  const waiting = weather.data === undefined && !weather.error;
  const verdict = judge(weather.data ?? null);
  const ordered = orderKinds(boards, verdict.mode);
  const week = boards[0]?.board.week ?? "";

  return (
    <div className="placeview">
      {heading && <h1 className="region-title">{region.name}</h1>}
      <div className="weather" role="status" aria-live="polite">
        {waiting ? (
          <span className="weather-now">날씨를 보는 중</span>
        ) : (
          <>
            {verdict.summary && (
              <span className="weather-now">
                지금 {region.name} <strong>{verdict.summary}</strong>
              </span>
            )}
            <span className="weather-why">{verdict.reason}</span>
          </>
        )}
      </div>
      {ordered.map(({ kind, board }) => (
        <Kind key={kind.key} kind={kind} board={board} region={region.name} />
      ))}
      <p className="source">
        출처: GenRank.com{week ? `, 기준 ${week}` : ""}. 실내와 야외를 나눈 것, 날씨로 순서를 정하는 기준, 가게를 늘어놓는 순서(이번 주 꼽은 AI가 많은 곳, 최근 4주 언급이 많은 곳 차례)는 Picker가
        정했어요. 순위는 AI가 많이 추천한 정도이며 가게의 품질이나 영업 여부는 아니에요. 날씨는 Open-Meteo에서 읽어요.
      </p>
    </div>
  );
}
