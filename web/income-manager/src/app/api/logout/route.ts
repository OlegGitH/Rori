import { NextResponse } from "next/server";
import { INCOME_COOKIE, sameOrigin } from "@income/lib/backend";
export async function POST(request: Request) {
  if (!sameOrigin(request)) return Response.json({ error: "Invalid origin" }, { status: 403 });
  const response = NextResponse.redirect(new URL("/login",request.url),303);
  response.cookies.set(INCOME_COOKIE, "", { httpOnly: true, sameSite: "strict", secure: new URL(request.url).protocol === "https:" || process.env.JARVIS_ENV === "production", path: "/", maxAge: 0 });
  return response;
}
