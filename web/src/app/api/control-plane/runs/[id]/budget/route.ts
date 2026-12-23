import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export const runtime = "nodejs";

export async function PATCH(request: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    const body = await request.text();
    if (body.length > 1024) return NextResponse.json({ error: "Budget request is too large" }, { status: 413 });
    return NextResponse.json(await roriAPI<unknown>(`/v1/runs/${encodeURIComponent(id)}/budget`, { method: "PATCH", body }));
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Budget update failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}
