import type { NextConfig } from "next";

const isBuild = process.env.NODE_ENV === "production";

// `pnpm build` writes a static site to out/, which the Go server embeds.
// During `pnpm dev` the API lives on :8080, so requests to /api are forwarded.
const config: NextConfig = {
  trailingSlash: true,
  skipTrailingSlashRedirect: true, // keep /api/... paths untouched in dev
  images: { unoptimized: true },
  ...(isBuild
    ? { output: "export" }
    : {
        async rewrites() {
          return [{ source: "/api/:path*", destination: "http://localhost:8080/api/:path*" }];
        },
      }),
};

export default config;
