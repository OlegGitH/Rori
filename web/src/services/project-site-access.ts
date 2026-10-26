export type ProjectSiteAccess = { project_id: string; require_auth: boolean; version: number; updated_by: string; updated_at: string };
async function request(id: string, init?: RequestInit): Promise<ProjectSiteAccess> {
 const response=await fetch(`/api/control-plane/projects/${encodeURIComponent(id)}/site-access`,{...init,cache:"no-store",headers:{"Content-Type":"application/json",...init?.headers}});
 if(!response.ok){const body=await response.json().catch(()=>({}));throw new Error(body.error??`Access policy request failed (${response.status})`)}
 return response.json();
}
export const projectSiteAccessService={
 get:(id:string)=>request(id),
 set:(id:string,require_auth:boolean,version:number,operation_key:string)=>request(id,{method:"PUT",body:JSON.stringify({require_auth,version,operation_key})}),
};
