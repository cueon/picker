export function Footer({ week }: { week?: string }) {
  return (
    <footer>
      출처: GenRank.com{week ? ` · 기준 ${week}` : ""}
      <br />
      순위는 주 1회 갱신됩니다.
    </footer>
  );
}
