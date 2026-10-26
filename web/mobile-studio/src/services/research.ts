import {backend,projectID} from '@studio/lib/backend';
import {packetSchema,parseDemandReport,parseDemandCritic,researchTaskID,type DemandPacket,type DemandAssessment,type DemandCritic} from '@studio/lib/research';
interface AlienTask{id:string;ref:string;project_id:string;work_id:string;operation_key:string;status:string;title:string}
interface TaskContext{task:AlienTask;entries:{kind:string;payload:{summary:string}}[]}
export interface ResearchView{task:AlienTask|null;criticTask:AlienTask|null;packet:DemandPacket|null;result:DemandAssessment|null;critic:DemandCritic|null;error:string}
export class ResearchUnavailable extends Error{constructor(public status:number){super('Research service unavailable');}}
async function read(path:string){const r=await backend(path);if(!r.ok)throw new ResearchUnavailable(r.status);return r.json();}
export function validateResearchTask(context:TaskContext,project:string,kind:'study'|'critic'){
 if(context.task.project_id!==project||!/^mobile-demand-\d{6}-/.test(context.task.operation_key)||kind==='critic'&&!context.task.operation_key.includes('-critic-')||kind==='study'&&context.task.operation_key.includes('-critic-'))throw new ResearchUnavailable(404);return context;
}
async function taskContext(id:string,project:string,kind:'study'|'critic'){return validateResearchTask(await read('/v1/alien-tasks/'+id),project,kind);}
function summary(context:TaskContext){return context.entries.filter(e=>e.kind==='report').at(-1)?.payload.summary;}
export async function loadDemandResearch():Promise<ResearchView>{
 const project=projectID(),bundle=await read('/v1/alien-project-context/'+project),refs=bundle.current?.content?.references??[],id=researchTaskID(refs,'study');
 const view:ResearchView={task:null,criticTask:null,packet:null,result:null,critic:null,error:''};if(!id)return view;
 const study=await taskContext(id,project,'study');view.task=study.task;
 const work=await read('/v1/work-items/'+study.task.work_id);if(work.project_id!==project||work.brief.source!=='mobile-studio/demand-research-v1')throw new ResearchUnavailable(404);
 try{view.packet=packetSchema.parse(JSON.parse(work.brief.content));const raw=summary(study);if(raw)view.result=parseDemandReport(raw,view.packet);}catch{view.error='The saved report or source packet failed validation. Inspect its original Rori record before relying on it.';return view;}
 const cid=researchTaskID(refs,'critic');if(!cid)return view;
 const review=await taskContext(cid,project,'critic');if(review.task.work_id!==study.task.work_id)throw new ResearchUnavailable(404);view.criticTask=review.task;
 try{const raw=summary(review);if(raw)view.critic=parseDemandCritic(raw,view.packet!);}catch{view.error='The second-pass report needs inspection in Rori; its structure or source references did not validate.';}
 return view;
}
