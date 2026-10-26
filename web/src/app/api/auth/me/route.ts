import { NextResponse } from "next/server";
import type { AuthUser } from "@/lib/auth";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export async function GET() {
  try {
    return NextResponse.json(await jarvisAPI<AuthUser>("/v1/auth/me"), { headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    const status = error instanceof JarvisAPIError ? error.status : 503;
    // Preserve the upstream status; only a 401 means the session is missing.
    return NextResponse.json({ error: status === 401 ? "Authentication is required" : "Identity check unavailable" }, { status });
  }
}
