export const notificationCategories=["tasks","providers","approvals","security","attention"] as const;
export type NotificationCategory=typeof notificationCategories[number];
export interface FeedEvent {routing_routes?:Record<string,string[]>;alien_task_id?:string;alien_task_ref?:string;alien_task_title?:string;id:string;run_id:string;sequence:number|null;type:string;actor:string;record_id:string;outcome:string;created_at:string;category:string;read:boolean;project_id:string;project_ref:string;project_title:string;work_id:string;work_ref:string;work_title:string;job_id:string;job_ref:string;model:string;credential_ref:string;credential_label:string;input_tokens:number|null;output_tokens:number|null;cost_usd:number|null;cost_estimated:boolean|null;reserved_usd:number|null}
export interface EventFeed {items:FeedEvent[];unread_count:number;preferences:{categories:NotificationCategory[]};next_before:string;has_more:boolean;as_of:string}
export interface FeedFilter {limit?:number;before?:string;project_id?:string;run_id?:string;type?:string;notifications?:boolean;unread?:boolean}
async function request<T>(url:string,init?:RequestInit):Promise<T>{const response=await fetch(url,{...init,cache:"no-store"});const body=await response.json();if(!response.ok)throw new Error(body.error??"Events unavailable");return body}
export const notificationService={
 feed(filter:FeedFilter={}):Promise<EventFeed>{const query=new URLSearchParams();for(const [key,value]of Object.entries(filter)){if(value!==undefined&&value!=="")query.set(key,String(value))}return request(`/api/control-plane/event-feed?${query}`)},
 read(event_ids:string[]){return request<{read:boolean}>("/api/control-plane/notifications/read",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({event_ids})})},
 preferences(categories:NotificationCategory[]){return request<{categories:NotificationCategory[]}>("/api/control-plane/notifications/preferences",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({categories})})},
};
