import type { NextConfig } from "next";

// Baseline browser protections for the console. Next needs inline scripts and
// styles, so the policy is a floor, not a nonce-based lock; it still stops
// framing, foreign script hosts, foreign connections and form posts elsewhere.
const csp = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${process.env.NODE_ENV === "development" ? " 'unsafe-eval'" : ""}`,
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self' data:",
  "connect-src 'self'",
  "frame-ancestors 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "object-src 'none'",
].join("; ");
const securityHeaders = [
  { key: "Content-Security-Policy", value: csp },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=(), usb=()" },
  ...(process.env.RORI_ENV === "production" ? [{ key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" }] : []),
];

const nextConfig: NextConfig = {
  async headers() { return [{ source: "/(.*)", headers: securityHeaders }]; },
  reactStrictMode: true,
  poweredByHeader: false,
  // The development indicator otherwise covers the phone's Home control.
  // Compile/runtime errors still surface in the development overlay.
  devIndicators: false,
  output: "standalone",
  // Build a candidate beside the running bundle so updates can be verified first.
  distDir: process.env.RORI_BUILD_DIR ?? ".next",
};

export default nextConfig;
