import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export async function DELETE(_: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    await roriAPI(`/v1/user-tokens/${encodeURIComponent(id)}`, { method: "DELETE" });
    return new NextResponse(null, { status: 204 });
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Token revocation failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}
