import { backend, projectID } from "@lab/lib/backend";
export async function GET(_request:Request,{params}:{params:Promise<{id:string}>}) {
  const {id}=await params;
  if (!/^[a-zA-Z0-9_-]{1,128}$/.test(id)) return Response.json({error:"Run not found"},{status:404});
  try {
    const response=await backend(`/v1/runs/${id}`);
    if (!response.ok) return new Response(await response.text(),{status:response.status,headers:{"Content-Type":"application/json"}});
    const run=await response.json();
    if (run.project_id!==projectID()) return Response.json({error:"Run not found"},{status:404});
    return Response.json({id:run.id,status:run.status,answer:run.answer,error:run.error,workflow_id:run.workflow_id},{headers:{"Cache-Control":"no-store"}});
  } catch { return Response.json({error:"Rori backend is unavailable."},{status:503}); }
}
