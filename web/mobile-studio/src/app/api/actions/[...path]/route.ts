import {backend,projectID,sameOrigin} from "@studio/lib/backend";
import {boundedText} from "@studio/lib/body";
export async function POST(request:Request,{params}:{params:Promise<{path:string[]}>}){
 if(!sameOrigin(request))return Response.json({error:"Invalid origin"},{status:403});
 const {path}=await params;const route=path.join("/");if(!/^(ideas|scans|ideas\/[A-Za-z0-9_-]{1,128}\/(decision|implement))$/.test(route))return Response.json({error:"Not found"},{status:404});
 try{const text=await boundedText(request,14000);const response=await backend(`/v1/projects/${projectID()}/mobile-studio/${route}`,{method:"POST",body:text});return new Response(await response.text(),{status:response.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store"}});}catch(error){return Response.json({error:error instanceof RangeError?"Input too large":"Rori is unavailable. Retry to recover the same operation."},{status:error instanceof RangeError?413:503});}
}
