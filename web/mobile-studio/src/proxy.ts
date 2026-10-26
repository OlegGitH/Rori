import {NextRequest,NextResponse} from "next/server";
// Separate app boundary; Go verifies the credential, not cookie presence.
export function proxy(request:NextRequest){if(request.cookies.has("mobile_studio_access"))return NextResponse.next();return NextResponse.redirect(new URL("/login",request.url));}
export const config={matcher:["/"]};
