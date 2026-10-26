import {backend,projectID} from "@studio/lib/backend";
export async function GET(){try{const r=await backend(`/v1/projects/${projectID()}/mobile-studio`);return new Response(await r.text(),{status:r.status,headers:{"Content-Type":"application/json","Cache-Control":"no-store"}});}catch{return Response.json({error:"Rori backend unavailable. Your saved ideas have not been deleted."},{status:503});}}
