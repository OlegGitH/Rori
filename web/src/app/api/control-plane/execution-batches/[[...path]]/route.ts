import { NextResponse } from "next/server";
import { jarvisAPI } from "@/services/server-api";
import { workFailure } from "@/services/work-errors";
import { sameOrigin } from "@/lib/same-origin";
export const runtime = "nodejs";
export async function GET(request: Request, context: {params: Promise<{path?: string[]}>}) { return forward(request, context); }
export async function POST(request: Request, context: {params: Promise<{path?: string[]}>}) { return forward(request, context); }
async function forward(request: Request, {params}: {params: Promise<{path?: string[]}>}) {
 const {path = []} = await params;
 const read = request.method === "GET" && (path.length === 0 || path.length === 1 && path[0] === "eligible");
 const create = request.method === "POST" && path.length === 0;
 const control = request.method === "POST" && path.length === 2 && /^[a-f0-9]{32}$/.test(path[0]) && ["start","resume","pause","stop","cancel-active"].includes(path[1]);
 if (!read && !create && !control) return NextResponse.json({error:"Not found"},{status:404});
 if (!read && !sameOrigin(request)) return NextResponse.json({error:"Invalid origin"},{status:403});
 try {
  const body = create ? await request.text() : undefined;
  if (body && new TextEncoder().encode(body).length > 16000) return NextResponse.json({error:"Queue request is too large"},{status:413});
  const key = request.headers.get("Idempotency-Key") ?? "";
  if (create && (!key || key.length > 200)) return NextResponse.json({error:"Idempotency key is required"},{status:400});
  const data = await jarvisAPI(`/v1/execution-batches${path.length ? "/"+path.join("/") : ""}`, {method:request.method,body,headers:create?{"Idempotency-Key":key}:undefined});
  return NextResponse.json(data,{status:create?201:200,headers:{"Cache-Control":"private, no-store"}});
 } catch (error) {return workFailure(error);}
}
