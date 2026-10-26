import { NextRequest, NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { AuthUser } from "@/lib/auth";

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "User request failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
}

export async function GET() {
  try { return NextResponse.json(await jarvisAPI<AuthUser[]>("/v1/users")); }
  catch (error) { return failure(error); }
}

export async function POST(request: NextRequest) {
  try {
    const body = await request.text();
    return NextResponse.json(await jarvisAPI<AuthUser>("/v1/users", { method: "POST", body }), { status: 201 });
  } catch (error) { return failure(error); }
}
