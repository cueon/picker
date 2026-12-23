import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { ThemeToggle } from "@/components/ThemeToggle";
import { themeInitScript } from "@/lib/theme";
import "pretendard/dist/web/variable/pretendardvariable-dynamic-subset.css";
import "./globals.css";

const title = "Picker: 오늘 어디 가지, 뭐 사지? AI한테 물어봐요";
const description =
  "이사, 입학, 캠핑처럼 살 게 많을 때 항목마다 AI가 추천한 브랜드를 한 장으로 모아 드려요. 데이터 출처: GenRank.com";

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
    siteName: "Picker",
    images: [{ url: "/og.png", width: 1200, height: 630, alt: "Picker: 오늘 어디 가지, 뭐 사지? AI한테 물어봐요" }],
  },
  twitter: { card: "summary_large_image", title, description, images: ["/og.png"] },
};

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#f5f2ea" },
    { media: "(prefers-color-scheme: dark)", color: "#15140f" },
  ],
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="ko" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeInitScript }} />
      </head>
      <body>
        <header className="top">
          <a className="brand" href="/">
            <svg viewBox="0 0 64 64" aria-hidden="true">
              <rect width="64" height="64" rx="14" fill="#17604a" />
              <path d="M18 12h28v40l-4-3-5 3-5-3-5 3-5-3-4 3z" fill="#fffdf8" />
              <path d="M24 22h16M24 30h16M24 38h10" stroke="#17604a" strokeWidth="3" strokeLinecap="round" />
            </svg>
            Picker
          </a>
          <ThemeToggle />
        </header>
        <main>{children}</main>
      </body>
    </html>
  );
}
