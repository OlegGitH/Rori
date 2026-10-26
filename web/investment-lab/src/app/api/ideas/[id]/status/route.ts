import { backend } from "@lab/lib/backend";
export async function GET(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-zA-Z0-9_-]{1,128}$/.test(id)) return Response.json({ error: "Not found" }, { status: 404 });
  try {
    const response = await backend(`/v1/investment/ideas/${encodeURIComponent(id)}/status`);
    return new Response(await response.text(), { status: response.status,
      headers: { "Content-Type": "application/json", "Cache-Control": "no-store" } });
  } catch { return Response.json({ error: "Status unavailable" }, { status: 503 }); }
}
