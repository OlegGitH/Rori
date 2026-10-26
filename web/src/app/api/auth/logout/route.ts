import { NextRequest, NextResponse } from "next/server";
import { AUTH_COOKIE } from "@/lib/auth";
import { signOut, withAuth } from "@workos-inc/authkit-nextjs";

export async function POST(request: NextRequest) {
	if (process.env.WORKOS_CLIENT_ID) {
		const auth = await withAuth();
		if (auth.user) await signOut({ returnTo: new URL("/login", request.url).toString() });
	}
  const response = NextResponse.json({ status: "signed out" });
	const secure = request.headers.get("x-forwarded-proto")?.split(",")[0].trim() === "https" || request.nextUrl.protocol === "https:";
	response.cookies.set(AUTH_COOKIE, "", { httpOnly: true, sameSite: "strict", secure, path: "/", maxAge: 0 });
  return response;
}
