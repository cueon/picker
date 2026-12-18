import type { Metadata } from "next";
import type { ReactNode } from "react";
import "./globals.css";

export const metadata: Metadata = {
  title: "픽리스트 · 뭐 사지? AI한테 물어봤어요",
  description: "내 물건이 AI 추천 순위에서 몇 위인지 영수증으로 확인해 보세요. 데이터 출처: GenRank.com",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="ko">
      <body>
        <main>{children}</main>
      </body>
    </html>
  );
}
