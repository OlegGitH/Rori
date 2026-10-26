import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { BackendDecision } from "@/services/backend-types";

export const runtime = "nodejs";

export async function POST(request: Request) {
  try {
    const body = await request.text();
    if (body.length > 65_536) return NextResponse.json({ error: "Decision proposal is too large" }, { status: 413 });
    return NextResponse.json(await jarvisAPI<BackendDecision>("/v1/decisions", { method: "POST", body }), { status: 201 });
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Decision proposal failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
  }
}
