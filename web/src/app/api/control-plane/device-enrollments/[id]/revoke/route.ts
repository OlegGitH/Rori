import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export async function POST(_: Request, { params }: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await params;
    return NextResponse.json(await jarvisAPI(`/v1/device-enrollments/${encodeURIComponent(id)}/revoke`, { method: "POST" }));
  } catch (error) {
    return NextResponse.json({ error: error instanceof Error ? error.message : "Enrollment revocation failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
  }
}
