import { NextResponse } from "next/server";
import { RadarAPIError, radarAPI } from "@radar/services/server-api";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

export async function GET(request: Request, { params }: { params: Promise<{ path?: string[] }> }) {
  const { path = [] } = await params;
  const suffix = path.length ? `/${path.map(encodeURIComponent).join("/")}` : "";
  const query = new URL(request.url).search;
  try {
    return NextResponse.json(await radarAPI<unknown>(`/v1/radar${suffix}${query}`), { headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    const status = error instanceof RadarAPIError ? error.status : 503;
    return NextResponse.json({ error: error instanceof Error ? error.message : "Radar service unavailable" }, { status, headers: { "Cache-Control": "no-store", ...(error instanceof RadarAPIError && error.retryAfter ? { "Retry-After": error.retryAfter } : {}) } });
  }
}

export async function POST(request: Request, { params }: { params: Promise<{ path?: string[] }> }) {
  const { path = [] } = await params;
  const suffix = path.length ? `/${path.map(encodeURIComponent).join("/")}` : "";
  try {
    const body = await request.text();
    return NextResponse.json(await radarAPI<unknown>(`/v1/radar${suffix}`, { method: "POST", body: body || "{}" }), { status: 202, headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    const status = error instanceof RadarAPIError ? error.status : 503;
    return NextResponse.json({ error: error instanceof Error ? error.message : "Radar refresh unavailable" }, { status, headers: { "Cache-Control": "no-store", ...(error instanceof RadarAPIError && error.retryAfter ? { "Retry-After": error.retryAfter } : {}) } });
  }
}
