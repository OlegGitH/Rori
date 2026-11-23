import { NextResponse } from "next/server";
import { sameOrigin } from "@/lib/same-origin";
import { RoriAPIError, roriAPI } from "@/services/server-api";

export const runtime = "nodejs";

const id = "[A-Za-z0-9_.:-]+";
/** Tenant-management and role endpoints the console may reach. Anything else
 *  is refused here, so this is not a general proxy to the API. The backend
 *  decides who may call each one; platform routes answer 403 to everyone but
 *  a platform administrator. */
const allowed: Record<string, RegExp[]> = {
  GET: ["platform/organizations", `platform/organizations/${id}/projects`, "platform/grants", "platform/admins", "organization", "shared-projects", "roles"].map((p) => new RegExp(`^${p}$`)),
  POST: ["platform/organizations", `platform/organizations/${id}/onboarding-token`, "platform/grants", "platform/admins"].map((p) => new RegExp(`^${p}$`)),
  PATCH: [`platform/organizations/${id}`].map((p) => new RegExp(`^${p}$`)),
  DELETE: [`platform/grants/${id}`, `platform/admins/${id}`].map((p) => new RegExp(`^${p}$`)),
};

/** The backend wraps its JSON error in a status line; show only the reason. */
export function tenancyErrorMessage(error: unknown): string {
  if (!(error instanceof Error)) return "Tenant management is unavailable";
  const json = error.message.slice(error.message.indexOf("{"));
  try {
    const parsed = JSON.parse(json) as { error?: unknown };
    if (typeof parsed.error === "string" && parsed.error) return parsed.error;
  } catch { /* fall through to the generic text */ }
  return error instanceof RoriAPIError && error.status < 500 ? "The request was refused" : "Tenant management is unavailable";
}

async function forward(request: Request, { params }: { params: Promise<{ path: string[] }> }) {
  const { path } = await params;
  let joined: string;
  try { joined = path.map(decodeURIComponent).join("/"); } catch { return NextResponse.json({ error: "Not found" }, { status: 404 }); }
  if (!allowed[request.method]?.some((pattern) => pattern.test(joined))) return NextResponse.json({ error: "Not found" }, { status: 404 });
  if (request.method !== "GET" && !sameOrigin(request)) return NextResponse.json({ error: "Cross-origin request blocked" }, { status: 403 });
  let body: string | undefined;
  if (request.method === "POST" || request.method === "PATCH") {
    body = await request.text();
    if (body.length > 8_000) return NextResponse.json({ error: "Request too large" }, { status: 413 });
  }
  const target = `/v1/${path.map((part) => encodeURIComponent(decodeURIComponent(part))).join("/")}`;
  try {
    const data = await roriAPI<unknown>(target, { method: request.method, ...(body !== undefined && body !== "" ? { body } : {}) });
    // Some answers carry a one-time sign-in token: never let anything cache them.
    return NextResponse.json(data, { status: request.method === "POST" ? 201 : 200, headers: { "Cache-Control": "no-store" } });
  } catch (error) {
    return NextResponse.json({ error: tenancyErrorMessage(error) }, { status: error instanceof RoriAPIError ? error.status : 503 });
  }
}

export { forward as GET, forward as POST, forward as PATCH, forward as DELETE };
