import type { NextConfig } from "next";

import { SECURITY_HEADERS } from "./lib/security-headers";

import { globalApiURL } from "./lib/global-api-url";

const API_URL = globalApiURL(process.env.API_URL, process.env.NODE_ENV === "production");

const nextConfig: NextConfig = {
  distDir: process.env.HELIVANTA_LOCAL_QA === "true" ? ".next-qa" : ".next",
  output: process.env.HELIVANTA_LOCAL_QA === "true" ? undefined : "standalone",
  outputFileTracingIncludes: { "/docs/downloads/*": ["./content/docs/downloads/**/*"] },
  transpilePackages: [
    "@helivanta/ui",
    "@helivanta/api",
    "@helivanta/emergency-access",
    "@tesserix/onboarding-contracts",
  ],
  poweredByHeader: false,
  async headers() {
    return [
      { source: "/:path*", headers: [...SECURITY_HEADERS] },
      {
        source: "/docs/:path*",
        headers: [
          { key: "Cache-Control", value: "private, no-store, max-age=0" },
          { key: "X-Robots-Tag", value: "noindex, nofollow" },
        ],
      },
      { source: "/signup/verify", headers: [{ key: "Referrer-Policy", value: "no-referrer" }] },
      { source: "/staff/accept", headers: [{ key: "Referrer-Policy", value: "no-referrer" }] },
      {
        source: "/api/emergency/access",
        headers: [{ key: "Referrer-Policy", value: "no-referrer" }],
      },
    ];
  },
  async rewrites() {
    return [
      // Same-origin API (spec D6): browser calls /api/*, Global API routes /v1/* to its owner.
      { source: "/api/:path*", destination: `${API_URL}/:path*` },
    ];
  },
};

export default nextConfig;
