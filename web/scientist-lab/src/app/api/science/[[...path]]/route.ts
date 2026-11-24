import {backend,projectID,sameOrigin} from "@lab/lib/backend";
import {boundedText} from "@lab/lib/body";
import {jsonRule} from "@lab/lib/routes";
async function handle(request:Request,context:{params:Promise<{path?:string[]}>}){
 const method=request.method;if(method!=="GET"&&!sameOrigin(request))return Response.json({error:"Invalid origin"},{status:403});
 const path=(await context.params).path?.join("/")??"";
 const rule=jsonRule(method,path);if(!rule)return Response.json({error:"Not found"},{status:404});
 try{const body=method==="GET"||method==="DELETE"?undefined:await boundedText(request,rule.limit);const query=new URL(request.url).search;
 const response=await backend(`/v1/projects/${projectID()}/science${path?"/"+path:""}${query}`,{method,body,headers:{"Idempotency-Key":request.headers.get("Idempotency-Key")??""}},rule.timeout);
 return new Response(response.status===204?null:await response.text(),{status:response.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store"}});
 }catch(error){return Response.json({error:error instanceof RangeError?"The request is too large":"Research backend unavailable. Retry with the same operation key."},{status:error instanceof RangeError?413:503});}}
export const GET=handle;export const POST=handle;export const PUT=handle;export const DELETE=handle;
