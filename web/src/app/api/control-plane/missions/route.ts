import { randomUUID } from "node:crypto";
import { NextResponse } from "next/server";
import { JarvisAPIError, jarvisAPI } from "@/services/server-api";

export const runtime = "nodejs";

interface Session { id: string }
interface AcceptedRun { id: string; session_id: string; status: string; workflow_id: string }

export async function POST(request: Request) {
  try {
    const raw = await request.text();
    if (raw.length > 32_768) return NextResponse.json({ error: "Mission request is too large" }, { status: 413 });
    const input = JSON.parse(raw) as { title?: unknown; message?: unknown; model?: unknown; project_id?: unknown; objective_id?: unknown };
    const title = typeof input.title === "string" ? input.title.trim() : "";
    const message = typeof input.message === "string" ? input.message.trim() : "";
    const model = typeof input.model === "string" ? input.model.trim() : "";
    const projectID = typeof input.project_id === "string" ? input.project_id.trim() : "";
    const objectiveID = typeof input.objective_id === "string" ? input.objective_id.trim() : "";
    if (!title || title.length > 160 || !message || message.length > 16_000 || model.length > 128 || projectID.length > 128 || objectiveID.length > 128) {
      return NextResponse.json({ error: "A title and mission brief are required" }, { status: 400 });
    }
    const session = await jarvisAPI<Session>("/v1/sessions", { method: "POST", body: JSON.stringify({ title }) });
    const run = await jarvisAPI<AcceptedRun>("/v1/runs", {
      method: "POST",
      headers: { "Idempotency-Key": randomUUID() },
      body: JSON.stringify({ session_id: session.id, message, project_id: projectID, objective_id: objectiveID, ...(model ? { model } : {}) }),
    });
    return NextResponse.json(run, { status: 202 });
  } catch (error) {
    return NextResponse.json(
      { error: error instanceof SyntaxError ? "Mission request must be valid JSON" : error instanceof Error ? error.message : "Mission submission failed" },
      { status: error instanceof JarvisAPIError ? error.status : error instanceof SyntaxError ? 400 : 503 },
    );
  }
}
