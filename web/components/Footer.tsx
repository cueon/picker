export function Footer({ week }: { week?: string }) {
  return (
    <footer>
      출처: GenRank.com{week ? `, 기준 ${week}` : ""}
      <br />
      순위는 주 1회 갱신됩니다. AI가 많이 추천한 정도를 보여 주며, 제품의 품질이나 판매 순위가 아닙니다.

    </footer>
  );
}
