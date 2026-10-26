import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";
import type { BackendObjective, BackendProject, BackendRun } from "@/services/backend-types";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message : "Project request failed" }, { status: error instanceof JarvisAPIError ? error.status : 503 });
}

export async function GET() {
  try {
    const [projects, objectives, runs] = await Promise.all([
      jarvisAPI<BackendProject[]>("/v1/projects?limit=100"),
      jarvisAPI<BackendObjective[]>("/v1/objectives?limit=100"),
      jarvisAPI<BackendRun[]>("/v1/runs?limit=100"),
    ]);
    return NextResponse.json({ projects, objectives, runs }, { headers: { "Cache-Control": "no-store" } });
  } catch (error) { return failure(error); }
}

export async function POST(request: Request) {
  try {
    const body = await request.text();
    if (body.length > 35_000) return NextResponse.json({ error: "Project request is too large" }, { status: 413 });
    return NextResponse.json(await jarvisAPI<BackendProject>("/v1/projects", { method: "POST", body }), { status: 201 });
  } catch (error) { return failure(error); }
}
