import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export const runtime = "nodejs";

export async function GET() {
  try { return NextResponse.json(await roriAPI<unknown>("/v1/readiness")); }
  catch (error) { return NextResponse.json({ error: error instanceof Error ? error.message : "Readiness check failed" }, { status: error instanceof RoriAPIError ? error.status : 503 }); }
}
