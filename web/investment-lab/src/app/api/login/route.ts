import { NextResponse } from "next/server";
import { apiOrigin, LAB_COOKIE, sameOrigin, projectID } from "@lab/lib/backend";
import { boundedText } from "@lab/lib/body";
export async function POST(request: Request) {
  if (!sameOrigin(request)) return Response.json({ error: "Invalid origin" }, { status: 403 });
  try {
    const raw = await boundedText(request, 4096);
    const parsed = JSON.parse(raw);
    const token = typeof parsed?.token === "string" ? parsed.token.trim() : "";
    if (!token || token.length > 2048 || !/^[\x21-\x7e]+$/.test(token)) return Response.json({ error: "Enter your access token." }, { status: 400 });
    // A valid identity alone is insufficient: an unconfigured or foreign project cannot sign in.
    const project = projectID();
    const verified = await fetch(`${apiOrigin()}/v1/projects/${project}/site-access`, { headers: { Authorization: `Bearer ${token}` }, cache: "no-store", redirect: "error", signal: AbortSignal.timeout(10000) });
    if (!verified.ok) {
      if (verified.status === 401) return Response.json({ error: "Invalid or expired token." }, { status: 401 });
      if (verified.status === 403 || verified.status === 404) return Response.json({ error: "No access to this project." }, { status: 403 });
      return Response.json({ error: "Authentication unavailable. Retry later." }, { status: 503 });
    }
    const response = NextResponse.json({ ok: true });
    response.cookies.set(LAB_COOKIE, token, { httpOnly: true, secure: new URL(request.url).protocol === "https:" || process.env.JARVIS_ENV === "production", sameSite: "strict", path: "/", maxAge: 8 * 3600 });
    return response;
  } catch (error) {
    if (error instanceof RangeError) return Response.json({ error: "Input too large" }, { status: 413 });
    if (error instanceof SyntaxError) return Response.json({ error: "Invalid login request" }, { status: 400 });
    return Response.json({ error: "Project connection unavailable. Check the app configuration and Rori API." }, { status: 503 });
  }
}
