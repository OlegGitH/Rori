import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const runtime = "nodejs";

export async function POST(_request: Request, { params }: { params: Promise<{ id: string; action: string }> }) {
  try {
    const { id, action } = await params;
    if (action !== "approve" && action !== "deny") return NextResponse.json({ error: "Unsupported approval action" }, { status: 400 });
    const result = await jarvisAPI<unknown>(`/v1/approvals/${encodeURIComponent(id)}/${action}`, { method: "POST", body: "{}" });
    return NextResponse.json(result);
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Approval update failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
  }
}
