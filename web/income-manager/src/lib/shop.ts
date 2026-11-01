import {apiOrigin} from "./backend";
export const publicID=(v:string)=>/^[a-f0-9]{32}$/.test(v);
export async function shopAPI(path:string,init:RequestInit={}){return fetch(apiOrigin()+"/v1/storefront/"+path,{...init,cache:"no-store",redirect:"error",signal:AbortSignal.timeout(20000)})}
