import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const runtime = "nodejs";

export async function GET() {
  try { return NextResponse.json(await jarvisAPI<unknown>("/v1/readiness")); }
  catch (error) { return NextResponse.json({ error: error instanceof Error ? error.message : "Readiness check failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 }); }
}
