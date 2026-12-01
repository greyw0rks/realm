import type { NextConfig } from "next";

const config: NextConfig = {
  poweredByHeader: false,
  devIndicators: false,
  output: process.env.REALM_STANDALONE === "1" ? "standalone" : undefined,
  async rewrites() {
    if (process.env.VERCEL === "1" && !process.env.REALM_API_URL) return [];
    return [{
      source: "/api/:path*",
      destination: (process.env.REALM_API_URL || "http://127.0.0.1:7071") + "/api/:path*",
    }];
  },
  async headers() {
    return [{
      source: "/:path*",
      headers: [
        { key: "X-Content-Type-Options", value: "nosniff" },
        { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
        { key: "X-Frame-Options", value: "DENY" }
      ]
    }];
  }
};

export default config;
