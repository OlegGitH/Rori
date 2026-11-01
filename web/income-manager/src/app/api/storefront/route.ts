import {backend,projectID} from "@income/lib/backend";
export async function GET(){try{const r=await backend(`/v1/projects/${projectID()}/income/storefront`);return new Response(await r.text(),{status:r.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store"}})}catch{return Response.json({error:"Storefront backend unavailable"},{status:503})}}
