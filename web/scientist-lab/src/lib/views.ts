import {amount,text,type Board,type ResearchRecord} from "../types";
export const routes:Record<string,{title:string;subtitle:string;kind?:string}>={
 dashboard:{title:"Citizen Scientist Lab",subtitle:"From Senior Software Engineer to Independent Computational Researcher"},
 program:{title:"Research program",subtitle:"A connected agenda for autonomous system correctness.",kind:"track"},
 ideas:{title:"Research Idea Radar",subtitle:"Turn curiosity into testable questions. Scores are explicit self-assessments.",kind:"idea"},
 questions:{title:"Question backlog",subtitle:"What do we not know—and what could we actually investigate?",kind:"question"},
 literature:{title:"Literature workspace",subtitle:"Separate established findings, uncertain interpretations and open gaps.",kind:"paper"},
 gaps:{title:"Scientific Gap Map",subtitle:"A gap is a question to investigate, not an automatic novelty claim.",kind:"gap"},
 experiments:{title:"Experiments",subtitle:"Freeze a method. Define its falsifier. Record what actually happened.",kind:"experiment"},
 "failure-lab":{title:"Failure Lab",subtitle:"Bounded local reference fixtures. No operating-system crash or external tool execution."},
 evidence:{title:"Evidence graph",subtitle:"Claims, observations and interpretations need different kinds of support."},
 results:{title:"Results & interpretations",subtitle:"What happened, what could explain it, and what it does not prove.",kind:"result"},
 notebook:{title:"Research notebook",subtitle:"A chronological record of predictions, surprises and next questions.",kind:"notebook"},
 articles:{title:"Articles",subtitle:"Write in Markdown or LaTeX, cite from the bibliography, freeze revisions and build PDFs."},
 files:{title:"Project files",subtitle:"Versioned data, code and figures. Every version keeps its SHA-256."},
 bibliography:{title:"Bibliography",subtitle:"BibTeX entries for citations, filled from DOIs and checked against Crossref."},
 outputs:{title:"Research outputs",subtitle:"Citable work starts with traceable methods, data and limitations.",kind:"publication"},
 publications:{title:"Publication pipeline",subtitle:"A review workflow, not automatic submission to an external venue.",kind:"publication"},
 software:{title:"Scientific software",subtitle:"Reusable infrastructure deserves its own reproducibility and maturity record.",kind:"software"},
 opportunities:{title:"External opportunities",subtitle:"Research leads to verify—not a feed of assumed-current calls or deadlines.",kind:"opportunity"},
 skills:{title:"Skill Gap Map",subtitle:"Self-assess with evidence. Choose a learning project that advances real research.",kind:"skill"},
 roadmap:{title:"Your path to independent research",subtitle:"Progress follows recorded outputs and milestone evidence, never page usage.",kind:"milestone"},
 timeline:{title:"Long-term research timeline",subtitle:"Ten phases, explicit completion criteria and a coherent research agenda.",kind:"milestone"},
 week:{title:"Your research week",subtitle:"One question. One paper. One experiment. One change of mind.",kind:"weekly"},
 today:{title:"Today in the lab",subtitle:"One focused session connected to the research program."},
 settings:{title:"Lab settings & records",subtitle:"Private identity, scientific safeguards, export and Rori integration."}
};
export const routeFor=(kind:string)=>Object.keys(routes).find(key=>routes[key].kind===kind)??"records";
export const href=(r:ResearchRecord)=>`/${routeFor(r.kind)}/${r.id}`;
export const careerStages=["Senior Software Engineer","Research Engineer","Independent Computational Researcher","Reproducible Experiments","External Scientific Collaboration","Citable Research","Peer-Reviewed Research","Coherent Research Program","Independent Scientist"];
export const phases=["Research Identity","First Independent Experiment","First Reproducible Public Artifact","External Collaboration","First Peer-Reviewed Output","Second Scientific Domain","Research Software","Original NeuroAI Work","Coherent Research Program","Independent Research Lab"];
export function researchLevel(records:ResearchRecord[]){
 const real=records.filter(r=>r.origin!=="seed"&&!r.archived_at);
 const outputs=real.filter(r=>r.kind==="publication"&&r.status==="published"&&(text(r,"doi")||text(r,"url")));
 if(outputs.length>=3&&real.some(r=>r.kind==="milestone"&&r.status==="completed"&&Number(r.data.phase)===10&&text(r,"completion_evidence")))return {level:7,name:"Independent Scientist",basis:"User-recorded research outputs and evidence for the final lab milestone; not a credential or external certification."};
 if(outputs.length>=3&&new Set(outputs.map(r=>text(r,"study"))).size>=2)return {level:6,name:"Research Program Builder",basis:"Recorded citable outputs in multiple studies; user-declared publication status."};
 if(outputs.some(r=>text(r,"peer_reviewed")==="accepted"&&text(r,"review_evidence")))return {level:5,name:"Published Scientist",basis:"User-recorded peer-review acceptance evidence; not independently verified by the app."};
 if(outputs.length&&real.some(r=>r.kind==="opportunity"&&r.status==="completed"))return {level:4,name:"Collaborative Researcher",basis:"Citable output and recorded external contribution."};
 if(outputs.length)return {level:3,name:"Independent Researcher",basis:"At least one recorded citable output."};
 if(real.some(r=>r.kind==="experiment_run"&&r.origin==="import"&&text(r,"artifact_hash")&&text(r,"artifact_url")))return {level:2,name:"Experimental Researcher",basis:"User-imported run with artifact and hash; reproducibility needs external checking."};
 if(real.some(r=>r.kind==="paper"&&r.status==="read")&&real.some(r=>r.kind==="question"))return {level:1,name:"Research Apprentice",basis:"Recorded research questions and critical reading."};
 return {level:0,name:"Explorer",basis:"Build questions, critically read literature, then record reproducible research. Starter content and fixtures do not certify progression."};
}
export function maturity(records:ResearchRecord[],study?:ResearchRecord){
 const scope=study?records.filter(r=>r.id===study.id||text(r,"study")===study.id):records;
 const protocols=scope.filter(r=>r.kind==="experiment");const papers=records.filter(r=>r.kind==="paper"&&r.status==="read"&&r.origin!=="seed");
 const clarity=study?["question","problem","gap","definitions","operationalization"].filter(k=>text(study,k)).length*20:0;
 return [{axis:"Question clarity",score:clarity},{axis:"Literature records",score:Math.min(100,papers.length*20)},{axis:"Novelty assessed",score:scope.some(r=>amount(r,"novelty")!==null&&text(r,"assessment_rationale"))?100:0},{axis:"Method documented",score:protocols.length?Math.round(protocols.reduce((sum,r)=>sum+["controls","confounders","randomization","sample_size","analysis","falsification"].filter(k=>text(r,k)).length/6*100,0)/protocols.length):0},{axis:"Reproduction records",score:scope.some(r=>r.kind==="dataset"&&r.origin!=="fixture"&&text(r,"sha256")&&text(r,"url"))?100:0},{axis:"Uncertainty recorded",score:scope.some(r=>r.kind==="result"&&text(r,"confidence_interval")&&text(r,"limitations"))?100:0},{axis:"External review",score:scope.some(r=>r.kind==="publication"&&text(r,"review_evidence"))?100:0},{axis:"Publication record",score:scope.some(r=>r.kind==="publication"&&["publication_ready","published"].includes(r.status))?100:0}];
}
// A documentation item counts as done only at full credit; partial items show
// their share. The total is the number of checklist items, not a quality score.
export function maturitySummary(items:Array<{axis:string;score:number}>){return {done:items.filter(i=>i.score>=100).length,total:items.length};}
export function maturityState(score:number){return score>=100?"done":score>0?"partial":"missing";}
export function totals(board:Board,kind:string){return Object.values(board.counts[kind]??{}).reduce((sum,n)=>sum+n,0)}
