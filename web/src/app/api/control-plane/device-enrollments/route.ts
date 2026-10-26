import { NextRequest, NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { DeviceEnrollment } from "@/types/auth";

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Enrollment request failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
}

export async function GET() {
  try { return NextResponse.json(await jarvisAPI<DeviceEnrollment[]>("/v1/device-enrollments?limit=50")); }
  catch (error) { return failure(error); }
}

export async function POST(request: NextRequest) {
  try {
    const body = await request.text();
    return NextResponse.json(await jarvisAPI<DeviceEnrollment>("/v1/device-enrollments", { method: "POST", body }), { status: 201 });
  } catch (error) { return failure(error); }
}
