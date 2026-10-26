import { NextRequest, NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { AuthUser } from "@/lib/auth";

export async function PATCH(request: NextRequest, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    const body = await request.text();
    return NextResponse.json(await jarvisAPI<AuthUser>(`/v1/users/${encodeURIComponent(id)}`, { method: "PATCH", body }));
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "User update failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
  }
}
