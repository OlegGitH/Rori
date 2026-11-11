import type { NextConfig } from "next";
import path from "node:path";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  output: "standalone",
  distDir: process.env.RORI_BUILD_DIR ?? ".next",
  turbopack: { root: path.resolve(process.cwd(), "..") },
};

export default nextConfig;
