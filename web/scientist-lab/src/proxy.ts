import { NextRequest, NextResponse } from "next/server";

// This app has its own boundary; do not inherit the parent console's proxy.
// Cookie presence is a routing hint only. Page/API access is verified by Go.
export function proxy(request: NextRequest) {
  if (request.cookies.has("science_access")) return NextResponse.next();
  return NextResponse.redirect(new URL("/login", request.url));
}
export const config = { matcher: ["/((?!login|api|_next|.*\\..*).*)"] };
