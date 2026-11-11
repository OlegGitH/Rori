import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export async function POST(_: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    return NextResponse.json(await roriAPI(`/v1/device-enrollments/${encodeURIComponent(id)}/revoke`, { method: "POST" }));
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Enrollment revocation failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}
