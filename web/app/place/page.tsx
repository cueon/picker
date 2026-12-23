"use client";

import Link from "next/link";
import { Suspense } from "react";
import { Footer } from "@/components/Footer";
import { PlaceView } from "@/components/PlaceView";
import { ErrorBox } from "@/components/StateViews";
import { pathSegment } from "@/lib/route";

function RegionView() {
  const slug = pathSegment("place");
  if (!slug) return <ErrorBox message="동네를 찾지 못했어요." />;
  return (
    <>
      <p className="lead">이 동네에서 AI가 많이 꼽은 곳을 오늘 날씨에 맞춰 보여 드려요.</p>
      <PlaceView slug={slug} heading />
      <div className="actions">
        <Link className="btn ghost" href="/">
          다른 동네 보기
        </Link>
      </div>
    </>
  );
}

export default function PlacePage() {
  return (
    <>
      <Suspense>
        <RegionView />
      </Suspense>
      <Footer />
    </>
  );
}
