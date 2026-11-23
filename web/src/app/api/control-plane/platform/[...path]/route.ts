import {sameOrigin} from "@/lib/same-origin";
import { NextResponse } from "next/server";
import { RoriAPIError, roriAPI, roriAPIResponse } from "@/services/server-api";

export const runtime = "nodejs";

const id = "[A-Za-z0-9_.:-]+";
/** Operations-platform endpoints the console may reach. Anything else is
 *  refused here, so this route is not a generic proxy to the API. */
const allowed: Record<string, RegExp[]> = {
  GET: ["alien-runtime-workers", "alien-runtime-fallbacks", "authority", "delegations", "settings", "settings/working-rules", "court", "trust", "security/overview", "findings", "incidents", `incidents/${id}`, "quarantines", "supply-chain",
    "tools", "mcp/servers", "data", "network", "topology", "graph", "fabric", "swarm", "chaos/drills", "twin", "red-team", "integrations", "integrations/apinex", "integrations/apinex/routing", "integrations/apinex/models", "integrations/apinex/balance", "project-scans", "project-scans/reports", "alien-agents", "alien-tasks", `alien-tasks/${id}`, `alien-project-context/${id}`, `alien-agents/${id}/tokens`, "cyberguard/overview", "cyberguard/auth-failures", "cyberguard/assets", "cyberguard/honeytokens", "cyberguard/hypotheses", "cyberguard/investigations", "cyberguard/collectors", "cyberguard/observations", "cyberguard/cases", "cyberguard/patterns", "cyberguard/responses", "cyberguard/receipts", "cyberguard/integrations", `cyberguard/evidence/${id}`, `cyberguard/hypotheses/${id}/versions`].map((p) => new RegExp(`^${p}$`)),
  POST: [`alien-runtime-workers/${id}/(?:resume|pause|stop|retry|allow-edits|read-only)`, `court/${id}/ruling`, "sentinel/scan", "incidents", "quarantines", `quarantines/${id}/release`, "firewall/test", "supply-chain/scan", "mcp/servers",
    `mcp/servers/${id}/discover`, `mcp/servers/${id}/pin`, "network/rules", "chaos/drills", `chaos/drills/${id}/abort`, "simulations", "red-team",
    "integrations/webhooks", `integrations/webhooks/${id}/test`, "project-scans", `project-scans/${id}/scan`, "alien-agents", "alien-tasks", `alien-agents/${id}/tokens`, `alien-tasks/${id}/review`, `alien-tasks/${id}/cancel`, `alien-tasks/${id}/handover`, `alien-project-context/${id}`, "cyberguard/assets", "cyberguard/honeytokens", "cyberguard/hypotheses", "cyberguard/investigations"].map((p) => new RegExp(`^${p}$`)),
  PUT: [`alien-runtime-workers/${id}/fallback`, "integrations/apinex", "integrations/apinex/routing", "settings", "settings/working-rules", `tools/${id}/policy`, `project-scans/${id}`].map((p) => new RegExp(`^${p}$`)),
  PATCH: [`alien-agents/${id}`, `findings/${id}`, `incidents/${id}`, `mcp/servers/${id}`, `integrations/webhooks/${id}`, `cyberguard/assets/${id}`, `cyberguard/hypotheses/${id}`].map((p) => new RegExp(`^${p}$`)),
  DELETE: [`alien-agents/${id}/tokens/${id}`, `network/rules/${id}`, `project-scans/${id}`, `cyberguard/assets/${id}`, `cyberguard/honeytokens/${id}`].map((p) => new RegExp(`^${p}$`)),
};
const queryKeys = new Set(["subject", "limit", "kind", "status", "days", "category", "agent_id", "hours", "project_id", "asset_id", "before", "proposal_id"]);

function failure(error: unknown) {
  return NextResponse.json({ error: error instanceof Error ? error.message.replace(/^Rori API \d+: /, "").replace(/^\{"error":"(.*)"\}\s*$/, "$1") : "Request failed" }, { status: error instanceof RoriAPIError ? error.status : 503 });
}

async function forward(request: Request, { params }: { params: Promise<{ path: string[] }> }) {
  const { path } = await params;
  const joined = path.map(decodeURIComponent).join("/");
 if(joined.startsWith("alien-runtime-workers/")&&request.method!=="GET"&&!sameOrigin(request))return NextResponse.json({error:"Invalid origin"},{status:403});
 if((joined==="integrations/apinex"||joined==="integrations/apinex/routing")&&request.method!=="GET"&&!sameOrigin(request))return NextResponse.json({error:"Invalid origin"},{status:403});
  if (joined.startsWith("cyberguard/") && request.method !== "GET" && !sameOrigin(request)) return NextResponse.json({ error: "Invalid origin" }, { status: 403 });
  if (!allowed[request.method]?.some((pattern) => pattern.test(joined))) return NextResponse.json({ error: "Not found" }, { status: 404 });
  const source = new URL(request.url).searchParams;
  const query = new URLSearchParams([...source].filter(([key]) => queryKeys.has(key)));
  const target = `/v1/${path.map((part) => encodeURIComponent(decodeURIComponent(part))).join("/")}${query.size ? `?${query}` : ""}`;
  try {
    if (joined === "data" && source.has("category")) {
      const response = await roriAPIResponse(`/v1/data/export?${query}`);
      if (!response.ok) return NextResponse.json({ error: (await response.json().catch(() => ({ error: "Export failed" }))).error }, { status: response.status });
      return new Response(response.body, { headers: { "Content-Type": "application/x-ndjson", "Content-Disposition": response.headers.get("Content-Disposition") ?? "attachment" } });
    }
    let body: string | undefined;
    if (request.method !== "GET" && request.method !== "DELETE") {
      body = await request.text();
      if (body.length > 70_000) return NextResponse.json({ error: "Request is too large" }, { status: 413 });
    }
    const slow = joined === "integrations/apinex/routing" || joined === "red-team" || joined.endsWith("/discover") || joined === "mcp/servers" || joined === "supply-chain/scan";
    const result = await roriAPI<unknown>(target, { method: request.method, body, signal: AbortSignal.timeout(slow ? 60_000 : 10_000) });
    // A planted honeytoken is shown once; nothing may cache that answer.
    if (result === undefined) return new NextResponse(null, { status: 204 });
    return NextResponse.json(result, joined.startsWith("cyberguard/") ? { headers: { "Cache-Control": "no-store" } } : undefined);
  } catch (error) { return failure(error); }
}

export { forward as GET, forward as POST, forward as PUT, forward as PATCH, forward as DELETE };
