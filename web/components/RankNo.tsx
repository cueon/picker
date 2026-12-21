/** The rank as a round badge; 1, 2 and 3 are tinted, and the number is always there. */
export function RankNo({ rank }: { rank: number }) {
  const tone = rank <= 3 ? ` r${rank}` : "";
  return (
    <span className={`rankno${tone}`}>
      <span aria-hidden="true">{rank}</span>
      <span className="sr-only">{rank}위</span>
    </span>
  );
}
