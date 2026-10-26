import { backend, projectID, sameOrigin } from "@lab/lib/backend";
const routes: Record<string,string> = { config:"", market:"/market", news:"/news", research:"/research", impact:"/impact", strategies:"/strategies" };
export async function POST(request: Request, { params }: { params: Promise<{action:string}> }) {
  if (!sameOrigin(request)) return Response.json({ error: "Invalid origin" }, { status: 403 });
  const { action } = await params;
  if (!Object.hasOwn(routes, action)) return Response.json({ error: "Unknown operation" }, { status: 404 });
  try {
    const body = await request.text();
    if (Buffer.byteLength(body)>12000) return Response.json({error:"Input too large"},{status:413});
    const response = await backend(`/v1/projects/${projectID()}/investment-workspace${routes[action]}`, { method:"POST", body, headers: {"Idempotency-Key":request.headers.get("Idempotency-Key")??""} });
    return new Response(await response.text(), {status:response.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store"}});
  } catch { return Response.json({error:"Rori backend is unavailable."},{status:503}); }
}
