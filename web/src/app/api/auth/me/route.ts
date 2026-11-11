import { NextResponse } from "next/server";
import type { AuthUser } from "@/lib/auth";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export async function GET() {
  try {
    return NextResponse.json(await roriAPI<AuthUser>("/v1/auth/me"), { headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    const status = error instanceof RoriAPIError ? error.status : 503;
    // Preserve the upstream status; only a 401 means the session is missing.
    return NextResponse.json({ error: status === 401 ? "Authentication is required" : "Identity check unavailable" }, { status });
  }
}
