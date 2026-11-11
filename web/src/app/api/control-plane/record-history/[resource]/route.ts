import { NextResponse } from "next/server";
import { roriAPI, RoriAPIError } from "@/services/server-api";
import { historyResources, type HistoryResource } from "@/services/record-history";
export const runtime = "nodejs";
export const dynamic = "force-dynamic";
export async function GET(request: Request, { params }: { params: Promise<{ resource: string }> }) {
  const { resource } = await params;
  if (!historyResources.includes(resource as HistoryResource)) return NextResponse.json({ error: "Unknown record collection" }, { status: 404 });
  const query = new URL(request.url).search;
  try { return NextResponse.json(await roriAPI(`/v1/record-history/${encodeURIComponent(resource)}${query}`, { signal: request.signal }), { headers: { "Cache-Control": "no-store" } }); }
  catch (error) { return NextResponse.json({ error: error instanceof Error ? error.message : "History unavailable" }, { status: error instanceof RoriAPIError ? error.status : 503, headers: { "Cache-Control": "no-store" } }); }
}
