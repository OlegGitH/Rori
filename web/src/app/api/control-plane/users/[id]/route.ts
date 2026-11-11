import { NextRequest, NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";
import type { AuthUser } from "@/lib/auth";

export async function PATCH(request: NextRequest, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    const body = await request.text();
    return NextResponse.json(await roriAPI<AuthUser>(`/v1/users/${encodeURIComponent(id)}`, { method: "PATCH", body }));
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "User update failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}
