import { NextRequest, NextResponse } from "next/server";
import { AUTH_COOKIE, type AuthUser } from "@/lib/auth";
import { JarvisAPIError, jarvisAPIWithToken } from "@/services/server-api";

export const runtime = "nodejs";

export async function POST(request: NextRequest) {
  if (process.env.JARVIS_ENV === "production") return NextResponse.json({ error: "Use organization sign-in" }, { status: 404 });
  let token = "";
  try {
    const body = await request.json() as { token?: string };
    token = body.token?.trim() ?? "";
  } catch {
    return NextResponse.json({ error: "Invalid login request" }, { status: 400 });
  }
  const minimumLength = process.env.JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN === "true" ? 4 : 32;
  if (token.length < minimumLength || token.length > 256) {
    return NextResponse.json({ error: "Invalid access token" }, { status: 401 });
  }
  try {
    const user = await jarvisAPIWithToken<AuthUser>(token, "/v1/auth/me");
    const response = NextResponse.json({ user });
		const secure = request.headers.get("x-forwarded-proto")?.split(",")[0].trim() === "https" || request.nextUrl.protocol === "https:";
    response.cookies.set(AUTH_COOKIE, token, {
      httpOnly: true,
      sameSite: "strict",
			secure,
      path: "/",
      maxAge: 60 * 60 * 12,
      priority: "high",
    });
    return response;
  } catch (error) {
    if (error instanceof JarvisAPIError && error.status === 403) {
      return NextResponse.json({ error: "Access is forbidden" }, { status: 403 });
    }
    if (error instanceof JarvisAPIError && error.status === 401) {
      const message = minimumLength === 4 && token.length < 32
        ? "Incorrect local password. Use the password configured for this machine."
        : "Invalid, expired, or revoked access token";
      return NextResponse.json({ error: message }, { status: 401 });
    }
    return NextResponse.json({ error: "Rori cannot verify sign-in right now. Check that the backend and database are running, then try again." }, { status: 503 });
  }
}
