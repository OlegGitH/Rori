import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { RadarAgentState } from "@/features/projects/radar-agent";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

// The dashboard needs the agent's status, not the saved articles.
const status = ({ generated_at, last_successful_check, latest_refresh }: RadarAgentState) => ({ generated_at, last_successful_check, latest_refresh });
const failure = (error: unknown, fallback: string) => NextResponse.json({ error: error instanceof Error ? error.message : fallback }, { status: error instanceof JarvisAPIError ? error.status : 503 });

export async function GET() {
  try { return NextResponse.json(status(await jarvisAPI<RadarAgentState>("/v1/radar/refresh")), { headers: { "Cache-Control": "no-store" } }); }
  catch (error) { return failure(error, "Radar agent status unavailable"); }
}

// The backend bounds the source search to 25 seconds, then queues the review.
export async function POST() {
  try { return NextResponse.json(status(await jarvisAPI<RadarAgentState>("/v1/radar/refresh", { method: "POST", body: "{}", signal: AbortSignal.timeout(35_000) })), { status: 202 }); }
  catch (error) { return failure(error, "The radar agent could not start"); }
}
