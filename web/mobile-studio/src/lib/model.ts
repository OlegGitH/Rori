import type {Idea,Ranking,Worker} from "@studio/types";
export function score(r:Ranking){return Math.round((r.demand*.25+r.feasibility*.25+r.differentiation*.2+r.value*.2+(100-r.risk)*.1)*100)/100;}
export function editable(w:Worker){return w.requested_mode==="workspace-write"&&w.allowed_mode==="workspace-write";}
export function implementationLabel(i:Idea){if(i.implementation_status==="awaiting_review")return "Handoff ready · review required";if(i.implementation_status==="accepted")return "Handoff accepted · build unverified";if(i.implementation_status)return i.implementation_status.replaceAll("_"," ");return i.status==="approved"?"Approved · waiting for implementation":"Awaiting proposal approval";}
export function iso(value:string){return new Date(value).toISOString().slice(0,19).replace("T"," ")+" UTC";}
