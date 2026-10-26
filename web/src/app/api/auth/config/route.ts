import { NextResponse } from "next/server";

export function GET() {
  return NextResponse.json({
    workos: Boolean(process.env.WORKOS_CLIENT_ID && process.env.WORKOS_API_KEY && process.env.WORKOS_COOKIE_PASSWORD),
    localTokens: process.env.JARVIS_ENV !== "production",
    shortToken: process.env.JARVIS_ENV !== "production" && process.env.JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN === "true",
  }, { headers: { "Cache-Control": "no-store" } });
}
