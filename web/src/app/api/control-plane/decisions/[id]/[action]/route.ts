import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const runtime = "nodejs";
const actions = new Set(["accept", "reject", "supersede"]);

export async function POST(_request: Request, { params }: { params: Promise<{ id: string; action: string }> }) {
  try {
    const { id, action } = await params;
    if (!actions.has(action)) return NextResponse.json({ error: "Unsupported decision action" }, { status: 400 });
    const result = await jarvisAPI<unknown>(`/v1/decisions/${encodeURIComponent(id)}/${action}`, { method: "POST", body: "{}" });
    return NextResponse.json(result);
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Decision update failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
  }
}
