import {cookies} from "next/headers";
import {shopAPI} from "@income/lib/shop";
import {boundedText} from "@income/lib/body";
import {sameOrigin} from "@income/lib/origin";
async function handle(request:Request,{params}:{params:Promise<{path:string[]}>}){
 const {path}=await params,route=path.join("/");
 if(!/^[a-f0-9]{32}\/(checkout|orders\/[a-f0-9]{32}\/download)$/.test(route))return Response.json({error:"Not found"},{status:404});
 if((request.method==="POST")!==route.endsWith("checkout"))return new Response(null,{status:405});
 if(request.method==="POST"&&!sameOrigin(request))return Response.json({error:"Invalid origin"},{status:403});
 try{
  const isCheckout=request.method==="POST";let body:undefined|string;let access="";
  if(isCheckout){body=await boundedText(request,2048);try{access=JSON.parse(body).access}catch{return Response.json({error:"Invalid checkout"},{status:400})};if(typeof access!=="string"||!/^[-a-zA-Z0-9_]{32,128}$/.test(access))return Response.json({error:"Invalid checkout capability"},{status:400})}
  else access=(await cookies()).get(`income_order_${path[2]}`)?.value??"";
  const response=await shopAPI(route,{method:request.method,body,headers:{"Content-Type":"application/json","Idempotency-Key":request.headers.get("Idempotency-Key")??"",...(!isCheckout?{"X-Income-Download":access}:{})}});
  const headers=new Headers({"Content-Type":response.headers.get("Content-Type")??"application/json","Cache-Control":"no-store","Referrer-Policy":"no-referrer"});
  const disposition=response.headers.get("Content-Disposition");if(disposition)headers.set("Content-Disposition",disposition);
  const text=await response.text();
  if(isCheckout&&response.ok){const result=JSON.parse(text);if(!/^[a-f0-9]{32}$/.test(result.order_id))throw Error("Invalid order identity");const secure=new URL(request.url).protocol==="https:"||process.env.JARVIS_ENV==="production";headers.append("Set-Cookie",`income_order_${result.order_id}=${access}; HttpOnly; SameSite=Lax; Path=/api/shop/${path[0]}/orders/${result.order_id}/download; Max-Age=604800${secure?"; Secure":""}`)}
  return new Response(text,{status:response.status,headers});
 }catch(e){return Response.json({error:e instanceof RangeError?"Request too large":"Payment service unavailable. Retry the saved order."},{status:e instanceof RangeError?413:503})}
}
export const GET=handle;export const POST=handle;
