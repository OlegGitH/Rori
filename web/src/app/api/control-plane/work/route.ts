import { NextResponse } from "next/server";
import { jarvisAPI } from "@/services/server-api";

import { workFailure } from "@/services/work-errors";

export const runtime = "nodejs";
export async function GET(request: Request) {
  const offset = new URL(request.url).searchParams.get("offset") ?? "0";
  if (!/^\d{1,7}$/.test(offset)) return NextResponse.json({ error: "Invalid offset" }, { status: 400 });
  try { return NextResponse.json(await jarvisAPI(`/v1/work-items?limit=100&offset=${offset}`)); }
  catch (error) { return workFailure(error); }
}
export async function POST(request: Request) {
  try {
    const body = await request.text();
    if (new TextEncoder().encode(body).length > 20000) return NextResponse.json({ error: "Work brief is too large" }, { status: 413 });
    const key = request.headers.get("Idempotency-Key") ?? "";
    if (!key || key.length > 256) return NextResponse.json({ error: "Idempotency key is required" }, { status: 400 });
    return NextResponse.json(await jarvisAPI("/v1/work-items", { method: "POST", headers: { "Idempotency-Key": key }, body }), { status: 201 });
  } catch (error) { return workFailure(error); }
}
