import type {SessionWorker,SessionWorkerAction,RuntimeFallback,RuntimeFallbackInput} from "@/types/session-workers";
export interface SessionWorkerService {list(signal?:AbortSignal):Promise<SessionWorker[]>;control(id:string,action:SessionWorkerAction):Promise<void>;fallbacks():Promise<RuntimeFallback[]>;saveFallback(id:string,input:RuntimeFallbackInput):Promise<RuntimeFallback>}
export const sessionWorkerService:SessionWorkerService={
 async list(signal){const response=await fetch("/api/control-plane/platform/alien-runtime-workers",{cache:"no-store",signal});const body=await response.json();if(!response.ok)throw new Error(body.error??"Cannot load local session workers");return body;},
 async control(id,action){const response=await fetch(`/api/control-plane/platform/alien-runtime-workers/${encodeURIComponent(id)}/${action}`,{method:"POST"});if(!response.ok){const body=await response.json();throw new Error(body.error??"Worker control failed");}},
 async fallbacks(){const response=await fetch("/api/control-plane/platform/alien-runtime-fallbacks",{cache:"no-store"});const body=await response.json();if(!response.ok)throw new Error(body.error??"Cannot load fallback policies");return body;},
 async saveFallback(id,input){const response=await fetch(`/api/control-plane/platform/alien-runtime-workers/${encodeURIComponent(id)}/fallback`,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(input)});const body=await response.json();if(!response.ok)throw new Error(body.error??"Cannot save fallback policy");return body;},
};
