import type {StudioService} from "@studio/types";
async function body(response:Response){if(response.status===204)return undefined;const result=await response.json();if(!response.ok)throw new Error(result.error??"Rori request failed");return result;}
export const studioService:StudioService={async board(){return body(await fetch("/api/board",{cache:"no-store"}));},async action(route,data){return body(await fetch("/api/actions/"+route,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(data)}));}};
