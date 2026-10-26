import {NextResponse} from "next/server";
import {jarvisAPI,JarvisAPIError} from "@/services/server-api";
import {sameOrigin} from "@/lib/same-origin";
async function forward(request:Request,{params}:{params:Promise<{path:string[]}>}){if(!sameOrigin(request))return NextResponse.json({error:"Invalid origin"},{status:403});const {path}=await params;const target=path.join("/");if(!(request.method==="PUT"&&target==="preferences"||request.method==="POST"&&target==="read"))return NextResponse.json({error:"Not found"},{status:404});const body=await request.text();if(body.length>10000)return NextResponse.json({error:"Request too large"},{status:413});try{return NextResponse.json(await jarvisAPI(`/v1/notifications/${target}`,{method:request.method,body}),{headers:{"Cache-Control":"private, no-store"}})}catch(e){return NextResponse.json({error:"Notification update failed. Refresh and retry."},{status:e instanceof JarvisAPIError?e.status:503})}}
export {forward as PUT,forward as POST};
