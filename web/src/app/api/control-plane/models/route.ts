import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const runtime = "nodejs";

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Model steward request failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
}

export async function GET() {
  try { return NextResponse.json(await jarvisAPI<unknown>("/v1/models")); } catch (error) { return failure(error); }
}

export async function PUT(request: Request) {
  try {
    const body = await request.text();
    if (body.length > 4096) return NextResponse.json({ error: "Model update is too large" }, { status: 413 });
    return NextResponse.json(await jarvisAPI<unknown>("/v1/models", { method: "PUT", body }));
  } catch (error) { return failure(error); }
}
