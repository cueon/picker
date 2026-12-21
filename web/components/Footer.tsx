export function Footer({ week }: { week?: string }) {
  return (
    <footer>
      출처: GenRank.com{week ? `, 기준 ${week}` : ""}
      <br />
      순위는 주 1회 갱신됩니다. AI가 많이 추천한 정도를 보여 주며, 제품의 품질이나 판매 순위가 아닙니다.
      <br />
      ChatGPT, Claude, Gemini, Google, 네이버 등의 이름과 로고는 각 소유자의 상표이며, 어느 서비스인지 알리는 데만 씁니다.
    </footer>
  );
}
