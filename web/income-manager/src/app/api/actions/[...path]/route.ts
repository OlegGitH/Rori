import { boundedText } from "@income/lib/body";
import { backend,projectID,sameOrigin } from "@income/lib/backend";
export async function POST(request:Request,context:{params:Promise<{path:string[]}>}) {
 if(!sameOrigin(request))return Response.json({error:"Invalid origin"},{status:403});
 const {path}=await context.params;const route=path.join("/");
 if(!/^(storefront|storefront\/state|products|products\/[a-f0-9]{32}\/publish|research|opportunities|opportunities\/[a-zA-Z0-9_-]{1,128}\/implement|work\/[a-zA-Z0-9_-]{1,128}\/start)$/.test(route))return Response.json({error:"Not found"},{status:404});
 try{const body=await boundedText(request,60000);
 const response=await backend(`/v1/projects/${projectID()}/income/${route}`,{method:"POST",body:body||"{}",headers:{"Idempotency-Key":request.headers.get("Idempotency-Key")??""}});
 return new Response(await response.text(),{status:response.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store"}});
 }catch(error){if(error instanceof RangeError)return Response.json({error:"Input too large"},{status:413});return Response.json({error:"Rori backend unavailable. Retry to recover the same task."},{status:503});}
}
