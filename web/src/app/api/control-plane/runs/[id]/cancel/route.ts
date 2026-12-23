import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export const runtime = "nodejs";

export async function POST(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    const result = await roriAPI<unknown>(`/v1/runs/${encodeURIComponent(id)}/cancel`, { method: "POST", body: "{}" });
    return NextResponse.json(result, { status: 202 });
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Cancellation failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}
