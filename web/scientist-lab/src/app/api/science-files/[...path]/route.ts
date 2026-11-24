import {backend,projectID,sameOrigin} from "@lab/lib/backend";
import {boundedBytes} from "@lab/lib/body";
import {BINARY_HEADERS,binaryRule} from "@lab/lib/routes";
// Uploads, downloads, exports and PDFs. Bytes pass through unchanged; the
// backend decides content type, disposition and the sandbox policy.
async function handle(request:Request,context:{params:Promise<{path:string[]}>}){
 const method=request.method;if(method!=="GET"&&!sameOrigin(request))return Response.json({error:"Invalid origin"},{status:403});
 const path=(await context.params).path.join("/");
 const rule=binaryRule(method,path);if(!rule)return Response.json({error:"Not found"},{status:404});
 try{
  const body=method==="POST"?await boundedBytes(request,rule.limit):undefined;
  const headers:Record<string,string>={"Idempotency-Key":request.headers.get("Idempotency-Key")??""};
  if(body)headers["Content-Type"]=request.headers.get("Content-Type")||"application/octet-stream";
  const response=await backend(`/v1/projects/${projectID()}/science/${path}${new URL(request.url).search}`,{method,body:body as BodyInit|undefined,headers},rule.timeout);
  const out=new Headers({"X-Content-Type-Options":"nosniff"});
  for(const name of BINARY_HEADERS){const value=response.headers.get(name);if(value)out.set(name,value)}
  if(!out.has("cache-control"))out.set("Cache-Control","no-store");
  return new Response(response.body,{status:response.status,headers:out});
 }catch(error){return Response.json({error:error instanceof RangeError?"Files are limited to 25 MiB":"Research backend unavailable. Try again."},{status:error instanceof RangeError?413:503});}
}
export const GET=handle;export const POST=handle;
