import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { BackendObjective } from "@/services/backend-types";

export const runtime = "nodejs";

export async function POST(request: Request) {
  try {
    const body = await request.text();
    if (body.length > 35_000) return NextResponse.json({ error: "Objective request is too large" }, { status: 413 });
    return NextResponse.json(await jarvisAPI<BackendObjective>("/v1/objectives", { method: "POST", body }), { status: 201 });
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Objective creation failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
  }
}
