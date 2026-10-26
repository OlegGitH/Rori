import { NextResponse } from "next/server";
import type { RadarAuthUser } from "@radar/lib/auth";
import { RadarAPIError, radarAPI } from "@radar/services/server-api";

export async function GET() {
  try {
    return NextResponse.json(await radarAPI<RadarAuthUser>("/v1/auth/me"), { headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    return NextResponse.json({ error: "Authentication is required" }, { status: error instanceof RadarAPIError ? error.status : 503 });
  }
}
