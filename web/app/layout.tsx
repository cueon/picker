import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import "./globals.css";

const title = "픽리스트: 뭐 사지? AI한테 물어봤어요";
const description =
  "이사, 입학, 캠핑처럼 살 게 많을 때 항목마다 AI가 꼽은 브랜드를 한 장으로 모아 드려요. 데이터 출처: GenRank.com";

export const metadata: Metadata = {
  // 공유 미리보기 이미지는 절대 주소가 필요하다. 배포 주소는 빌드할 때 환경 변수로 넣는다.
  metadataBase: new URL(process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:8080"),
  title,
  description,
  openGraph: {
    title,
    description,
    type: "website",
    locale: "ko_KR",
    siteName: "픽리스트",
    images: [{ url: "/og.png", width: 1200, height: 630, alt: "픽리스트: 뭐 사지? AI한테 물어봤어요" }],
  },
  twitter: { card: "summary_large_image", title, description, images: ["/og.png"] },
};

export const viewport: Viewport = { themeColor: "#f4f1ea" };

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="ko">
      <body>
        <main>{children}</main>
      </body>
    </html>
  );
}
