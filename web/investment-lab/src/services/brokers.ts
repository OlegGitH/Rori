import type { BrokerConnection, BrokerConnectionInput, BrokerCredential, BrokerCredentialInput, BrokerWorkspace } from "@lab/types/brokers";
export interface BrokerService {
 load():Promise<BrokerWorkspace>;
 saveKeys(input:BrokerCredentialInput):Promise<BrokerCredential>;
 connect(input:BrokerConnectionInput,key:string):Promise<BrokerConnection>;
 sync(id:string,key:string):Promise<void>;
 disconnect(id:string,key:string):Promise<void>;
}
async function request<T>(path:string,body?:unknown,key?:string):Promise<T>{
 const response=await fetch(`/api/brokers${path}`,{method:body===undefined?"GET":"POST",cache:"no-store",headers:{"Content-Type":"application/json",...(key?{"Idempotency-Key":key}:{})},body:body===undefined?undefined:JSON.stringify(body)});
 const data=await response.json();if(!response.ok)throw new Error(data.error??"Broker connection request failed.");return data as T;
}
export class HTTPBrokerService implements BrokerService {
 load(){return request<BrokerWorkspace>("")}
 saveKeys(input:BrokerCredentialInput){return request<BrokerCredential>("/credentials",input)}
 connect(input:BrokerConnectionInput,key:string){return request<BrokerConnection>("",input,key)}
 async sync(id:string,key:string){await request(`/${encodeURIComponent(id)}/sync`,{},key)}
 async disconnect(id:string,key:string){await request(`/${encodeURIComponent(id)}/disconnect`,{},key)}
}
export const brokerStatus:Record<string,string>={credential_changed:"Keys changed during sync",connected:"Verified snapshot",authentication_failed:"Key rejected",permission_denied:"Missing read permissions",rate_limited:"Broker rate limit",unavailable:"Broker unavailable",timeout:"Sync timed out",invalid_response:"Unexpected broker response",redirect_blocked:"Redirect blocked",credential_revoked:"Key missing or revoked",policy_blocked:"Blocked by network policy",vault_unavailable:"Vault unavailable"};
export function needsBrokerVerification(c:BrokerConnection){return !!c.latest&&!!c.credential_updated_at&&Date.parse(c.credential_updated_at)>Date.parse(c.latest.checked_at)}
export function connectionStatus(c:BrokerConnection){return c.disconnected?"Disconnected":c.credential_status==="revoked"?"Stored key revoked":needsBrokerVerification(c)?"Keys changed · verify again":c.latest?brokerStatus[c.latest.status]??"Sync unavailable":"Not verified yet"}
export function isStale(c:BrokerConnection,now:number){return !!c.last_good&&(c.disconnected||c.credential_status==="revoked"||needsBrokerVerification(c)||c.latest?.status!=="connected"||now-Date.parse(c.last_good.checked_at)>15*60*1000)}
export function brokerMoney(value:string|undefined,currency:string|undefined){if(value===undefined||!currency)return "Not supplied";const number=Number(value);return Number.isFinite(number)?`${number.toLocaleString("en-US",{maximumFractionDigits:2})} ${currency}`:"Not supplied"}
export function brokerRetrySeconds(c:BrokerConnection,now:number){if(!c.latest||needsBrokerVerification(c))return 0;return Math.max(0,Math.ceil((Date.parse(c.latest.checked_at)+Math.max(60,c.latest.retry_after)*1000-now)/1000))}
