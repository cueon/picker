import type { AI, Highlight } from "@/lib/api";
import { hook } from "@/lib/consensus";

/** One dot per AI service; the first `count` are filled. Which AI is which does not matter on the card. */
function CountDots({ count, total }: { count: number; total: number }) {
  return (
    <span className="agree-dots" aria-hidden="true">
      {Array.from({ length: total }, (_, i) => (
        <i key={i} className={i < count ? "on" : ""} />
      ))}
    </span>
  );
}

function Block({ title, tone, items }: { title: string; tone: "unanimous" | "split"; items: Highlight[] }) {
  if (items.length === 0) return null;
  return (
    <section className={`card-block ${tone}`}>
      <h3>{title}</h3>
      <ul>
        {items.map((h) => (
          <li key={h.item + h.brandId}>
            <span className="card-item">{h.item}</span>
            <span className="card-name">
              {h.rank}위 {h.name}
            </span>
            <span className="card-count">
              <CountDots count={h.count} total={h.total} />
              {h.count}/{h.total}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * The picture that gets shared: a fixed-size receipt with what the AI services
 * agree and disagree on. It is drawn off screen and only ever turned into an
 * image, so it is hidden from assistive technology.
 */
export function ConsensusCard({
  name,
  week,
  host,
  ais,
  unanimous,
  split,
  cardRef,
}: {
  name: string;
  week: string;
  host: string;
  ais: AI[];
  unanimous: Highlight[];
  split: Highlight[];
  cardRef: React.RefObject<HTMLDivElement | null>;
}) {
  const line = hook({ unanimous, split });
  return (
    <div className="paper sharecard" ref={cardRef} aria-hidden="true">
      <div className="card-head">
        <span className="card-brand">픽리스트</span>
        <span className="card-kind">AI 합의 영수증</span>
      </div>
      <h2>{name} 준비물</h2>
      <div className="sub">AI {ais.length}곳에 물어봤어요, 기준 {week}</div>
      {line && <p className="card-hook">{line}</p>}
      <hr className="rule" />
      <Block title="AI가 만장일치로 추천해요" tone="unanimous" items={unanimous} />
      <Block title="AI끼리 의견이 갈려요" tone="split" items={split} />
      {ais.length > 0 && <p className="card-ais">{ais.map((a) => a.label).join(", ")}</p>}
      <hr className="rule" />
      <div className="card-foot">
        <div>출처: GenRank.com</div>
        <div className="card-url">{host}</div>
      </div>
    </div>
  );
}
