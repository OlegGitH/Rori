import { authenticatedWebsiteAccess, SiteAccessUnavailable } from "../../../../../../shared/project-site-access";
import { NextRequest, NextResponse } from "next/server";
import { RADAR_AUTH_COOKIE, type RadarAuthUser } from "@radar/lib/auth";
import { RadarAPIError, radarAPIWithToken } from "@radar/services/server-api";

export const runtime = "nodejs";

export async function POST(request: NextRequest) {
  let token = "";
  try {
    token = ((await request.json()) as { token?: string }).token?.trim() ?? "";
  } catch {
    return NextResponse.json({ error: "Invalid login request" }, { status: 400 });
  }
  const minimumLength = process.env.JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN === "true" ? 4 : 32;
  if (token.length < minimumLength || token.length > 256) return NextResponse.json({ error: "Invalid access token" }, { status: 401 });
  try {
    const user = await radarAPIWithToken<RadarAuthUser>(token, "/v1/auth/me");
    if(!await authenticatedWebsiteAccess(process.env.JARVIS_API_URL??"http://127.0.0.1:8080",process.env.RADAR_PROJECT_ID??"",token))return NextResponse.json({error:"No access to this project"},{status:403});
    const response = NextResponse.json({ user });
    const secure = request.headers.get("x-forwarded-proto")?.split(",")[0].trim() === "https" || request.nextUrl.protocol === "https:";
    response.cookies.set(RADAR_AUTH_COOKIE, token, { httpOnly: true, sameSite: "strict", secure, path: "/", maxAge: 60 * 60 * 12, priority: "high" });
    return response;
  } catch (error) {
    const status = error instanceof RadarAPIError || error instanceof SiteAccessUnavailable ? error.status : 503;
    if (status === 401) return NextResponse.json({ error: "Invalid or expired access token" }, { status: 401 });
    if (status === 403 || status === 404) return NextResponse.json({ error: "Access is forbidden" }, { status: 403 });
    if (status === 429) return NextResponse.json({ error: "Sign-in is temporarily rate limited. Try again shortly." }, { status: 429 });
    return NextResponse.json({ error: "Rori authentication is unavailable. Your token has not been identified as invalid; try again when the backend recovers." }, { status: 503 });
  }
}
