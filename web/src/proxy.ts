import { authkit, handleAuthkitHeaders } from "@workos-inc/authkit-nextjs";
import { NextRequest, NextResponse } from "next/server";
import { AUTH_COOKIE } from "@/lib/auth";

export async function proxy(request: NextRequest) {
  if (request.cookies.has(AUTH_COOKIE)) return NextResponse.next();
  const workOSEnabled = Boolean(process.env.WORKOS_CLIENT_ID && process.env.WORKOS_API_KEY && process.env.WORKOS_COOKIE_PASSWORD);
  if (workOSEnabled) {
    const { session, headers, authorizationUrl } = await authkit(request);
    if (!session.user && authorizationUrl) return handleAuthkitHeaders(request, headers, { redirect: authorizationUrl });
    return handleAuthkitHeaders(request, headers);
  }
  const login = new URL("/login", request.url);
  if (request.nextUrl.pathname !== "/") login.searchParams.set("returnTo", request.nextUrl.pathname);
  return NextResponse.redirect(login);
}

export const config = {
  matcher: ["/((?!login|auth|api/auth|v1/device|_next/static|_next/image|favicon.ico|.*\\..*).*)"],
};
