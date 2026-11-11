import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export const runtime = "nodejs";

export async function POST() {
  try { return NextResponse.json(await roriAPI<unknown>("/v1/models/refresh", { method: "POST", body: "{}" })); }
  catch (error) { return NextResponse.json({ error: error instanceof Error ? error.message : "Steward refresh failed" }, { status: error instanceof RoriAPIError ? error.status : 503 }); }
}
