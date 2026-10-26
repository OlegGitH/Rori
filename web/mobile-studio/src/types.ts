export interface IdeaContent{problem:string;audience:string;solution:string;platforms:string[];budget_pln:number;constraints:string;sources:string[];origin:"manual"|"starter";repository_url?:string;application_url?:string}
export interface Idea{id:string;ref:string;project_id:string;title:string;content:IdeaContent;status:"idea"|"approved"|"rejected";accepted_scan_id:string;implementation_task_id:string;implementation_status:string;created_at:string}
export interface Ranking{idea_id:string;demand:number;feasibility:number;differentiation:number;value:number;risk:number;confidence:number;rationale:string;plan:string;source_refs:string[]}
export interface Assessment{snapshot_hash:string;summary:string;live_research:false;rankings:Ranking[]}
export interface Scan{id:string;ref:string;worker_id:string;task_id:string;task_status:string;status:"queued"|"proposed"|"invalid"|"canceled";report_id:string;result:Assessment|null;error:string;created_at:string;completed_at:string|null}
export interface Worker{id:string;name:string;runtime:string;model:string;requested_mode:string;allowed_mode:string;observed_state:string;desired_state:string;last_seen:string;quota_blocked:boolean;observed_tokens_total:number;observed_token_chunks:number}
export interface Board{project_id:string;ideas:Idea[];scans:{scan:Scan;result_hash:string}[];workers:Worker[];release:{native_build:string;store_publishing:string;monitoring:string;authority:string}}
export interface StudioService{board():Promise<Board>;action(route:string,body:unknown):Promise<unknown>}
