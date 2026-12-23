import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";
import type { BackendObjective } from "@/services/backend-types";

export const runtime = "nodejs";

export async function PATCH(request: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const body = await request.text();
    if (body.length > 35_000) return NextResponse.json({ error: "Objective request is too large" }, { status: 413 });
    const { id } = await params;
    return NextResponse.json(await roriAPI<BackendObjective>(`/v1/objectives/${encodeURIComponent(id)}`, { method: "PATCH", body }));
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Objective update failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}
