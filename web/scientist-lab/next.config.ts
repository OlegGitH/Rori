import type { NextConfig } from "next";
import path from "node:path";
const config: NextConfig = { poweredByHeader: false, outputFileTracingRoot: path.resolve(process.cwd(), ".."), distDir: process.env.SCIENCE_BUILD_DIR ?? (process.env.SCIENCE_BUILD === "1" ? ".next-build" : process.env.SCIENCE_E2E === "1" ? ".next-e2e" : ".next"), reactStrictMode: true, output: "standalone", turbopack: { root: path.resolve(process.cwd(), "..") }, async headers() { return [{ source: "/:path*", headers: [{ key: "X-Content-Type-Options", value: "nosniff" }, { key: "X-Frame-Options", value: "DENY" }, { key: "Referrer-Policy", value: "no-referrer" }, { key: "Cache-Control", value: "private, no-store" }] }]; } };
export default config;
