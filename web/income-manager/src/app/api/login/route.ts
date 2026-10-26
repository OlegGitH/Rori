import { boundedText } from "@income/lib/body";
import { NextResponse } from "next/server";
import { apiOrigin, INCOME_COOKIE, sameOrigin, projectID } from "@income/lib/backend";
export async function POST(request: Request) {
  if (!sameOrigin(request)) return Response.json({ error: "Invalid origin" }, { status: 403 });
  try {
    const raw = await boundedText(request,4096);
    if (Buffer.byteLength(raw) > 4096) return Response.json({ error: "Invalid token" }, { status: 400 });
    const parsed=JSON.parse(raw);
    const token=typeof parsed?.token === "string" ? parsed.token.trim() : "";
    if (typeof token !== "string" || token.length > 2048 || !token.trim()) return Response.json({ error: "Enter your access token." }, { status: 400 });
    const verified = await fetch(`${apiOrigin()}/v1/projects/${projectID()}/site-access`, { headers: { Authorization: `Bearer ${token}` }, cache: "no-store", signal: AbortSignal.timeout(10000) });
    if (!verified.ok) return Response.json({ error: verified.status === 401 ? "Invalid or expired token." : "Authentication unavailable. Retry later." }, { status: verified.status === 401 ? 401 : 503 });
    const response = NextResponse.json({ ok: true });
    response.cookies.set(INCOME_COOKIE, token, { httpOnly: true, secure: new URL(request.url).protocol === "https:" || process.env.JARVIS_ENV === "production", sameSite: "strict", path: "/", maxAge: 8 * 3600 });
    return response;
  } catch(error) { if(error instanceof RangeError)return Response.json({error:"Input too large"},{status:413});if(error instanceof SyntaxError)return Response.json({error:"Invalid login request"},{status:400});return Response.json({ error: "Rori API is unavailable." }, { status: 503 }); }
}
