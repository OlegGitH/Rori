import type { NextConfig } from "next";
import path from "node:path";
const config: NextConfig = { poweredByHeader: false, distDir: process.env.INCOME_E2E === "1" ? ".next-e2e" : process.env.INCOME_BUILD_DIR ?? ".next", reactStrictMode: true, output: "standalone", turbopack: { root: path.resolve(process.cwd(), "..") }, async headers() { return [{ source: "/:path*", headers: [{ key: "X-Content-Type-Options", value: "nosniff" }, { key: "X-Frame-Options", value: "DENY" }, { key: "Referrer-Policy", value: "no-referrer" }, { key: "Cache-Control", value: "private, no-store" }] }]; } };
export default config;
