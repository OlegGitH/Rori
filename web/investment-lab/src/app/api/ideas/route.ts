import { backend, projectID, sameOrigin } from "@lab/lib/backend";
export async function POST(request: Request) {
  if (!sameOrigin(request)) return Response.json({ error: "Invalid origin" }, { status: 403 });
  try {
    const body = await request.text();
    if (Buffer.byteLength(body) > 16000) return Response.json({ error: "Input too large" }, { status: 413 });
    const response = await backend(`/v1/projects/${projectID()}/investment-ideas`, { method: "POST", body,
      headers: { "Idempotency-Key": request.headers.get("Idempotency-Key") ?? "" } });
    return new Response(await response.text(), { status: response.status, headers: { "Content-Type": "application/json", "Cache-Control": "no-store" } });
  } catch { return Response.json({ error: "Backend unavailable" }, { status: 503 }); }
}
