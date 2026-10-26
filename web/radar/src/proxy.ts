import { NextRequest, NextResponse } from "next/server";
import { RADAR_AUTH_COOKIE } from "@radar/lib/auth";
import { websiteRequiresAuth,authenticatedWebsiteAccess,SiteAccessUnavailable } from "../../shared/project-site-access";
function unavailable(error: unknown) {
 const limited=error instanceof SiteAccessUnavailable&&error.status===429;
 return new NextResponse(limited?"Website access check rate limited. Try again shortly.":"Website access unavailable. Try again shortly.",{status:limited?429:503,headers:{"Cache-Control":"no-store",...(error instanceof SiteAccessUnavailable&&error.retryAfter?{"Retry-After":error.retryAfter}:{})}});
}
export async function proxy(request:NextRequest){
 const token=request.cookies.get(RADAR_AUTH_COOKIE)?.value;
 if(token){
  try{if(await authenticatedWebsiteAccess(process.env.JARVIS_API_URL??"http://127.0.0.1:8080",process.env.RADAR_PROJECT_ID??"",token))return NextResponse.next()}
  catch(error){return unavailable(error)}
 }
 // Only a deliberately public introduction is allowed without identity.
 // All saved news, analysis, refreshes and API operations remain protected.
 if(request.nextUrl.pathname==="/"){
  try{if(!(await websiteRequiresAuth(process.env.JARVIS_API_URL??"http://127.0.0.1:8080",process.env.RADAR_PROJECT_ID??"")))return NextResponse.next()}
  catch(error){return unavailable(error)}
 }
 const login=new URL("/login",request.url);login.searchParams.set("returnTo",request.nextUrl.pathname);return NextResponse.redirect(login);
}
export const config={matcher:["/((?!login|api/auth|api/health|api/radar|_next/static|_next/image|favicon.ico|.*\\..*).*)"]};
