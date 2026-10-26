import { NextResponse } from "next/server";
import { LAB_COOKIE, sameOrigin } from "@lab/lib/backend";
export async function POST(request: Request) {
  if (!sameOrigin(request)) return Response.json({ error: "Invalid origin" }, { status: 403 });
  const response = NextResponse.json({ ok: true });
  response.cookies.set(LAB_COOKIE, "", { httpOnly: true, sameSite: "strict", secure: new URL(request.url).protocol === "https:" || process.env.JARVIS_ENV === "production", path: "/", maxAge: 0 });
  return response;
}
