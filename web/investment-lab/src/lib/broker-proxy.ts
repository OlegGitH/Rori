import { backend,projectID,sameOrigin } from "./backend";
export function brokerSuffix(segments:string[],method:string):string|null{
 if(segments.length===0&&(method==="GET"||method==="POST"))return "";
 if(method!=="POST")return null;
 if(segments.length===1&&segments[0]==="credentials")return "/credentials";
 if(segments.length===2&&/^[A-Za-z0-9_-]{1,128}$/.test(segments[0])&&["sync","disconnect"].includes(segments[1]))return `/${segments[0]}/${segments[1]}`;
 return null;
}
export async function brokerProxy(request:Request,segments:string[]){
 const suffix=brokerSuffix(segments,request.method);if(suffix===null)return Response.json({error:"Unknown broker operation"},{status:404});
 if(request.method!=="GET"&&!sameOrigin(request))return Response.json({error:"Invalid origin"},{status:403});
 try {
  const body=request.method==="GET"?undefined:await request.text();if(body&&Buffer.byteLength(body)>6000)return Response.json({error:"Input too large"},{status:413});
  const response=await backend(`/v1/projects/${projectID()}/investment-workspace/brokers${suffix}`,{method:request.method,body,headers:{"Idempotency-Key":request.headers.get("Idempotency-Key")??""}},20000);
  return new Response(await response.text(),{status:response.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store",...(response.headers.has("Retry-After")?{"Retry-After":response.headers.get("Retry-After")!}:{})}});
 }catch{return Response.json({error:"Rori backend is unavailable. Reload to check whether the connection was saved."},{status:503})}
}
