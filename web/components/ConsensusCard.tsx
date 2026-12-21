import type { AI, Highlight } from "@/lib/api";
import { hook } from "@/lib/consensus";

import { verdictsOf } from "@/lib/agreement";
import { AiMarks } from "./AiMarks";

function Block({ title, tone, items, ais }: { title: string; tone: "unanimous" | "split"; items: Highlight[]; ais: AI[] }) {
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
              {h.count}/{h.total}
            </span>
            <span className="card-marks">
              <AiMarks verdicts={verdictsOf(ais, h.cells ?? [])} />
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
        <span className="card-brand">Picker</span>
        <span className="card-kind">AI 합의 영수증</span>
      </div>
      <h2>{name} 준비물</h2>
      <div className="sub">AI {ais.length}곳에 물어봤어요, 기준 {week}</div>
      {line && <p className="card-hook">{line}</p>}
      <hr className="rule" />
      <Block title="AI가 만장일치로 추천해요" tone="unanimous" items={unanimous} ais={ais} />
      <Block title="AI끼리 의견이 갈려요" tone="split" items={split} ais={ais} />
      <hr className="rule" />
      <div className="card-foot">
        <div>출처: GenRank.com</div>
        <div className="card-url">{host}</div>
      </div>
    </div>
  );
}
