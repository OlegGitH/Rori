import { NextRequest, NextResponse } from "next/server";
import { websiteRequiresAuth } from "../../shared/project-site-access";
export async function proxy(request: NextRequest) {
 // A cookie is only a hint; protected routes validate it through the API.
 if (request.cookies.has("investment_access")) return NextResponse.next();
 try {
  const required=await websiteRequiresAuth(process.env.JARVIS_API_URL??"http://127.0.0.1:8080",process.env.INVESTMENT_PROJECT_ID??"");
  if(!required)return NextResponse.next();
  return NextResponse.redirect(new URL("/login",request.url));
 }catch{return new NextResponse("Website access unavailable. Try again shortly.",{status:503,headers:{"Cache-Control":"no-store"}})}
}
export const config={matcher:["/"]};
