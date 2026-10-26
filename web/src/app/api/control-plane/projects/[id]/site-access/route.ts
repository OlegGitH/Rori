import { NextResponse } from "next/server";
import { JarvisAPIError,jarvisAPI } from "@/services/server-api";
import { sameOrigin } from "@/lib/same-origin";
export const runtime="nodejs";
export const dynamic="force-dynamic";
type Context={params:Promise<{id:string}>};
async function proxy(context:Context,init?:RequestInit){
 try{const {id}=await context.params;return NextResponse.json(await jarvisAPI(`/v1/projects/${encodeURIComponent(id)}/site-access`,init),{headers:{"Cache-Control":"no-store"}})}
 catch(error){return NextResponse.json({error:error instanceof Error?error.message:"Access policy unavailable"},{status:error instanceof JarvisAPIError?error.status:503})}
}
export async function GET(_request:Request,context:Context){return proxy(context)}
export async function PUT(request:Request,context:Context){
 if(!sameOrigin(request))return NextResponse.json({error:"Cross-origin request blocked"},{status:403});
 const body=await request.text();if(body.length>2000)return NextResponse.json({error:"Request too large"},{status:413});
 return proxy(context,{method:"PUT",body});
}
