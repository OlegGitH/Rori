import {z} from "zod";
const asOf=z.string().regex(/^\d{4}-\d{2}-\d{2}$/), month=z.string().regex(/^\d{4}-(0[1-9]|1[0-2])$/);
const text=z.string().max(6000), key=z.string().regex(/^[A-Za-z0-9_-]{1,100}$/),ids=z.array(key).max(20),score=z.number().int().min(0).max(100);
export const sourceSchema=z.object({id:key,title:text,url:z.string().url().refine(value=>{const u=new URL(value);return ['http:','https:'].includes(u.protocol)&&!u.username&&!u.password;}),published:text,scope:text,notes:text,limits:text});
const candidate=z.object({key,existing_idea_id:z.string().max(128),title:text,problem:text,audience:text,solution:text,november_catalyst:text,signal_type:z.enum(['observed','forecast','hypothesis']),demand:score,feasibility:score,confidence:score,competition:text,monetization:text,risk:text,validation_test:text,decision:text,source_ids:ids});
export const packetSchema=z.object({as_of:asOf,research_month:month,collector:text,sources:z.array(sourceSchema).min(1).max(30),existing_ideas:z.array(z.object({id:z.string().max(128)})).max(200)});
const assessment=z.object({as_of:asOf,research_month:month,summary:text,limitations:z.array(text).max(30),groups:z.array(z.object({id:key,name:text,why_now:text,source_ids:ids,ideas:z.array(candidate).min(1).max(15)})).min(5).max(6),shortlist:z.array(z.object({key,rank:z.number().int().min(1).max(3),reason:text,mvp:text,week1_validation:text,kill_criteria:text,effort:text})).length(3)});
const critic=z.object({as_of:asOf,research_month:month,review_type:z.literal('same_provider_adversarial_second_pass'),verdict:text,summary:text,issues:z.array(z.object({severity:text,idea_key:text,issue:text,source_ids:ids,remedy:text})).max(30),recommended_next_action:text,hold:z.array(key).max(15),release_blockers:z.array(text).max(20),confidence_note:text});
export type DemandPacket=z.infer<typeof packetSchema>;
export type DemandAssessment=z.infer<typeof assessment>;
export type DemandCandidate=z.infer<typeof candidate>;
export type DemandCritic=z.infer<typeof critic>;
export function parseDemandReport(raw:string,packet:DemandPacket):DemandAssessment{
 if(raw.length>32000)throw new Error('Report exceeds the saved report limit');
 const r=assessment.parse(JSON.parse(raw)),allowed=new Set(packet.sources.map(s=>s.id)),ideas=r.groups.flatMap(g=>g.ideas),keys=new Set(ideas.map(i=>i.key));
 if(r.as_of!==packet.as_of||r.research_month!==packet.research_month)throw new Error('Research horizon differs from source packet');
 if(ideas.length<12||ideas.length>15||keys.size!==ideas.length)throw new Error('Invalid candidate set');
 for(const refs of [...r.groups.map(g=>g.source_ids),...ideas.map(i=>i.source_ids)])if(refs.some(id=>!allowed.has(id)))throw new Error('Unknown source reference');
 if(ideas.some(i=>!i.source_ids.length&&(i.signal_type!=='hypothesis'||i.confidence>30)))throw new Error('Unsourced demand requires explicit low confidence');
 const mapped=ideas.map(i=>i.existing_idea_id).filter(Boolean).sort(),expected=packet.existing_ideas.map(i=>i.id).sort();
 if(JSON.stringify(mapped)!==JSON.stringify(expected))throw new Error('Existing ideas were omitted or duplicated');
 if(new Set(r.shortlist.map(s=>s.key)).size!==3||new Set(r.shortlist.map(s=>s.rank)).size!==3||r.shortlist.some(s=>!keys.has(s.key)))throw new Error('Invalid shortlist references');
 return r;
}
export function parseDemandCritic(raw:string,packet:DemandPacket){if(raw.length>16000)throw new Error('Review exceeds limit');const c=critic.parse(JSON.parse(raw)),ids=new Set(packet.sources.map(s=>s.id));if(c.as_of!==packet.as_of||c.research_month!==packet.research_month)throw new Error('Review horizon differs from source packet');if(c.issues.some(i=>i.source_ids.some(id=>!ids.has(id))))throw new Error('Unknown review source');return c;}
export function researchTaskID(references:string[],kind:'study'|'critic'){const prefix=kind==='study'?'rori-research-task:':'rori-research-critic:';return references.slice().reverse().find(r=>r.startsWith(prefix)&&/^[a-f0-9]{32}$/.test(r.slice(prefix.length)))?.slice(prefix.length);}
