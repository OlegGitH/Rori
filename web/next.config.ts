import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  // The development indicator otherwise covers the phone's Home control.
  // Compile/runtime errors still surface in the development overlay.
  devIndicators: false,
  output: "standalone",
  // Build a candidate beside the running bundle so updates can be verified first.
  distDir: process.env.JARVIS_BUILD_DIR ?? ".next",
};

export default nextConfig;
