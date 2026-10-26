import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const runtime = "nodejs";

export async function POST() {
  try { return NextResponse.json(await jarvisAPI<unknown>("/v1/models/refresh", { method: "POST", body: "{}" })); }
  catch (error) { return NextResponse.json({ error: error instanceof Error ? error.message : "Steward refresh failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 }); }
}
