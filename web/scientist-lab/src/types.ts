export interface Field {key:string;label:string;type:"text"|"textarea"|"number"|"select"|"list"|"reference"|"references"|"url"|"date"|"json";required:boolean;options?:string[];kinds?:string[];min?:number;max?:number}
export interface Definition {label:string;prefix:string;statuses:string[];fields:Field[]}
export interface ResearchRecord {id:string;project_id:string;ref:string;kind:string;title:string;status:string;data:Record<string,unknown>;origin:"seed"|"user"|"fixture"|"import";version:number;method_locked_at:string|null;method_hash:string|null;actor:string;created_at:string;updated_at:string;archived_at:string|null}
export interface Relation {id:string;source_id:string;target_id:string;relation:string;note:string;actor:string}
export interface Board {schema:Record<string,Definition>;records:ResearchRecord[];relations:Relation[];counts:Record<string,Record<string,number>>;capabilities:{local_fixtures:boolean;external_agent_runner:boolean;measured_process_runner?:boolean;publication_submission:boolean;max_workspace_records:number}}
export type Input={kind:string;title:string;status:string;data:Record<string,unknown>;origin:string;base_version:number};
export interface Trial {id:string;ordinal:number;timestamp:string;data:{trial_id:string;condition:string;scenario:string;decision:string;steps:string[];input:unknown;output:unknown;state_before:unknown;state_after:unknown;outcome:string;model:string;model_version:string;prompt_version:string;environment_version:string;latency_ms:number|null;token_count:number;error:string;tool_call:string;tool_result:string}}
export const text=(r:ResearchRecord|undefined,key:string)=>typeof r?.data[key]==="string"?String(r.data[key]):"";
export const amount=(r:ResearchRecord,key:string)=>typeof r.data[key]==="number"?Number(r.data[key]):null;
export const label=(r:ResearchRecord)=>text(r,"code")||r.ref;
export const human=(value:string)=>value.replaceAll("_"," ");
