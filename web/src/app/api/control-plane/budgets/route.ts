import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export const runtime = "nodejs";

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Budget request failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
}

export async function GET() {
  try { return NextResponse.json(await roriAPI<unknown>("/v1/budgets")); } catch (error) { return failure(error); }
}

export async function PUT(request: Request) {
  try {
    const body = await request.text();
    if (body.length > 8192) return NextResponse.json({ error: "Budget update is too large" }, { status: 413 });
    return NextResponse.json(await roriAPI<unknown>("/v1/budgets", { method: "PUT", body }));
  } catch (error) { return failure(error); }
}
