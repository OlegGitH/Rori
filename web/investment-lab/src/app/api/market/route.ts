import { backend, projectID } from "@lab/lib/backend";
export async function GET() {
  try {
    const response = await backend(`/v1/projects/${projectID()}/investment-workspace`);
    return new Response(await response.text(), { status: response.status, headers: { "Content-Type": "application/json", "Cache-Control": "no-store" } });
  } catch { return Response.json({ error: "Rori backend is unavailable." }, { status: 503 }); }
}
