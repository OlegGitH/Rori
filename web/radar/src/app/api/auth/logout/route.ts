import { NextRequest, NextResponse } from "next/server";
import { RADAR_AUTH_COOKIE } from "@radar/lib/auth";

export async function POST(request: NextRequest) {
  const response = NextResponse.json({ status: "signed out" });
  const secure = request.headers.get("x-forwarded-proto")?.split(",")[0].trim() === "https" || request.nextUrl.protocol === "https:";
  response.cookies.set(RADAR_AUTH_COOKIE, "", { httpOnly: true, sameSite: "strict", secure, path: "/", maxAge: 0 });
  return response;
}
