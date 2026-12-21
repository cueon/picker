/**
 * Hand-drawn illustrations, as inline SVG so they follow the light and dark
 * colours through CSS variables and cost no extra request. The receipt paper
 * and its ink follow the theme like the real receipts on the pages; only the
 * 1st, 2nd and 3rd place tints and the numbers on them are fixed.
 */

const PAPER = "var(--paper)";
const GOLD = "#f6dd8a";
const SILVER = "#dfe3e8";
const BRONZE = "#ecc9a6";
const INK = "var(--ink)";
const ON_BADGE = "#1b1913"; // the badges keep their light tints, so their number stays dark

/** A receipt path with a zigzag bottom edge, x from 28 to 116. */
const RECEIPT = `M28 20a6 6 0 0 1 6-6h76a6 6 0 0 1 6 6V112${"l-4 6l-4-6".repeat(11)}z`;

function Sparkle({ x, y, size, opacity = 1 }: { x: number; y: number; size: number; opacity?: number }) {
  const r = size;
  const d = `M${x} ${y - r}Q${x} ${y} ${x + r} ${y}Q${x} ${y} ${x} ${y + r}Q${x} ${y} ${x - r} ${y}Q${x} ${y} ${x} ${y - r}z`;
  return <path d={d} style={{ fill: "var(--accent)", opacity }} />;
}

/** The home picture: a receipt with a ranking on it, and a magnifier over it. */
export function HeroArt({ className }: { className?: string }) {
  const rows = [
    { y: 54, fill: GOLD, n: "1", bar: 38, chip: "#e0f2e6", chipMark: "#17603a" },
    { y: 72, fill: SILVER, n: "2", bar: 30, chip: "#f8e3e3", chipMark: "#a23b3b" },
    { y: 90, fill: BRONZE, n: "3", bar: 34, chip: "#efeadb", chipMark: "#6b665a" },
  ];
  return (
    <svg className={className} viewBox="0 0 160 140" role="img" aria-label="돋보기로 영수증 순위를 살펴보는 그림">
      <ellipse cx="72" cy="130" rx="50" ry="5" style={{ fill: "var(--ink)", opacity: 0.08 }} />
      <path d={RECEIPT} fill={PAPER} style={{ stroke: "var(--line)", strokeWidth: 2 }} />
      <rect x="46" y="26" width="52" height="7" rx="3.5" fill={INK} opacity="0.75" />
      <path d="M38 42H106" stroke={INK} strokeOpacity="0.35" strokeWidth="1.5" strokeDasharray="4 3" />
      {rows.map((r) => (
        <g key={r.n}>
          <circle cx="44" cy={r.y} r="7.5" fill={r.fill} />
          <text x="44" y={r.y + 3.4} textAnchor="middle" fontSize="9.5" fontWeight="800" fill={ON_BADGE} style={{ fontFamily: "inherit" }}>
            {r.n}
          </text>
          <rect x="57" y={r.y - 3.5} width={r.bar} height="7" rx="3.5" fill={INK} opacity="0.22" />
          <rect x="97" y={r.y - 4.5} width="14" height="9" rx="4.5" fill={r.chip} />
          <path d={r.n === "1" ? `M101 ${r.y + 1.5}l3-3.2l3 3.2` : r.n === "2" ? `M101 ${r.y - 1.5}l3 3.2l3-3.2` : `M101.5 ${r.y}h5`} stroke={r.chipMark} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" fill="none" />
        </g>
      ))}
      <g>
        <circle cx="112" cy="98" r="19" style={{ fill: "var(--surface)", stroke: "var(--accent)", strokeWidth: 5 }} fillOpacity="0.88" />
        <path d="M103 92Q106 86 113 85" style={{ stroke: "var(--accent)", strokeWidth: 3, opacity: 0.45 }} fill="none" strokeLinecap="round" />
        <path d="M126 112L145 131" style={{ stroke: "var(--accent)", strokeWidth: 8 }} strokeLinecap="round" />
        <path d="M105 99l5 5l9-10" style={{ stroke: "var(--accent)", strokeWidth: 3.4 }} fill="none" strokeLinecap="round" strokeLinejoin="round" />
      </g>
      <Sparkle x={16} y={38} size={9} />
      <Sparkle x={140} y={26} size={7} opacity={0.7} />
      <Sparkle x={148} y={62} size={4.5} opacity={0.5} />
    </svg>
  );
}

/** For "nothing found" and for errors: an empty receipt and a magnifier that found nothing. */
export function EmptyArt({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 120 100" role="img" aria-label="아무것도 찾지 못한 그림">
      <ellipse cx="54" cy="94" rx="38" ry="4" style={{ fill: "var(--ink)", opacity: 0.08 }} />
      <path
        d={`M20 14a5 5 0 0 1 5-5h58a5 5 0 0 1 5 5V80${"l-3.6 5l-3.6-5".repeat(10)}z`}
        fill={PAPER}
        style={{ stroke: "var(--line)", strokeWidth: 2 }}
      />
      <path d="M32 26H76M32 38H68M32 50H60" stroke={INK} strokeOpacity="0.22" strokeWidth="5" strokeLinecap="round" strokeDasharray="1 9" />
      <g>
        <circle cx="82" cy="66" r="17" style={{ fill: "var(--surface)", stroke: "var(--accent)", strokeWidth: 5 }} fillOpacity="0.9" />
        <path d="M94 79L110 95" style={{ stroke: "var(--accent)", strokeWidth: 8 }} strokeLinecap="round" />
        <path d="M76.5 60.5Q77 56 82 56Q87.5 56 87.5 61Q87.5 64.5 83.5 66Q82 66.7 82 69" style={{ stroke: "var(--accent)", strokeWidth: 3.2 }} fill="none" strokeLinecap="round" strokeLinejoin="round" />
        <circle cx="82" cy="74.5" r="2" style={{ fill: "var(--accent)" }} />
      </g>
      <Sparkle x={12} y={30} size={6} opacity={0.6} />
      <Sparkle x={104} y={22} size={8} opacity={0.8} />
    </svg>
  );
}
